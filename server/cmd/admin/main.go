package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"livegame/internal/admin"
	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
	"livegame/internal/storage"
	"livegame/internal/wuxing"
)

func main() {
	memory := flag.Bool("memory", false, "isolated in-memory admin")
	hash := flag.Bool("hash", false, "read a password from stdin and print its hash")
	auto := flag.Bool("auto-migrate", false, "apply pending migrations on startup")
	flag.Parse()
	if *hash {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			log.Fatal("未读取到密码")
		}
		h, err := admin.HashPassword(strings.TrimRight(line, "\r\n"))
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(h)
		return
	}
	if e := godotenv.Load(".env"); e != nil && !os.IsNotExist(e) {
		log.Fatal("server/.env 格式有误")
	}
	users, err := admin.LoadUsers(os.Getenv("ADMIN_USERS_FILE"))
	if err != nil {
		log.Fatal(err)
	}
	catalog, err := admin.NewCatalog(p.Registry{"wuxing": wuxing.Step, "poll": p.Vote}, admin.DefaultSpecs()...)
	if err != nil {
		log.Fatal(err)
	}
	opt := admin.Options{
		Catalog: catalog, Users: users,
		Hosts:   []string{"127.0.0.1:8788", "localhost:8788", "127.0.0.1:5174", "localhost:5174"},
		Origins: []string{"http://127.0.0.1:5174", "http://localhost:5174"},
	}
	addr := "127.0.0.1:8788"
	if host := os.Getenv("ADMIN_HTTPS_HOST"); host != "" {
		if *memory || strings.ContainsAny(host, "/: \t\r\n") {
			log.Fatal("ADMIN_HTTPS_HOST 仅允许数据库模式下的 HTTPS 域名")
		}
		addr = ":8788"
		opt.Hosts = []string{host}
		opt.Origins = []string{"https://" + host}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *memory {
		opt.Repo = admin.NewMemoryRepo()
	} else {
		store, err := storage.Connect()
		if err != nil {
			log.Fatal(err)
		}
		defer store.Close()
		if err := store.Check(ctx); err != nil {
			log.Fatal(err)
		}
		if storage.AutoMigrateEnabled(*auto) {
			if err := store.UpgradeAndLog(ctx); err != nil {
				log.Fatal(err)
			}
		}
		db, _ := store.MySQL()
		repo := admin.NewMySQLRepo(db)
		if !repo.Ready() {
			log.Fatal("缺少后台表，请先运行 npm run db:update")
		}
		opt.Repo, opt.Rooms = repo, store
		if fr, err := fulfillment.NewMySQLRepo(store); err == nil && fr.Ready() {
			opt.Reviews = fulfillment.NewAdminReviews(fr)
		}
	}
	svc, err := admin.New(opt)
	if err != nil {
		log.Fatal(err)
	}
	srv := http.Server{Addr: addr, Handler: svc.Routes(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		t, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = srv.Shutdown(t)
	}()
	log.Printf("管理接口监听 %s /admin/api", addr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
