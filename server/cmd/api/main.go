package main

import (
	"context"
	"flag"
	"github.com/joho/godotenv"
	"livegame/internal/admin"
	p "livegame/internal/platform"
	"livegame/internal/storage"
	"livegame/internal/transport"
	"livegame/internal/wuxing"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

func main() {
	memory := flag.Bool("memory", false, "isolated demo")
	check := flag.Bool("check", false, "ping only")
	migrate := flag.Bool("migrate", false, "create missing tables")
	upgrade := flag.Bool("upgrade", false, "apply pending versioned migrations and exit")
	dbStatus := flag.Bool("db-status", false, "list pending migrations")
	auto := flag.Bool("auto-migrate", false, "apply pending migrations on startup")
	managed := flag.Bool("admin-config", false, "use apps and published config from admin tables")
	flag.Parse()
	if e := godotenv.Load(".env"); e != nil && !os.IsNotExist(e) {
		log.Fatal("server/.env 格式有误")
	}
	store := storage.Memory()
	if !*memory {
		var err error
		store, err = storage.Connect()
		if err != nil {
			log.Fatal(err)
		}
	} else if *check || *migrate || *upgrade || *dbStatus || *managed {
		log.Fatal("内存模式不操作数据库")
	}
	defer store.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := store.Check(ctx); err != nil {
		log.Fatal(err)
	}
	log.Println("连接检查通过", store.Mode())
	if *check {
		return
	}
	if *migrate {
		if e := store.Migrate(); e != nil {
			log.Fatal(e)
		}
		log.Println("lg_rooms / lg_events 已就绪")
		return
	}
	if *dbStatus {
		todo, e := store.Pending(ctx)
		if e != nil {
			log.Fatal(e)
		}
		if len(todo) == 0 {
			log.Println("数据库结构已是最新")
		}
		for _, v := range todo {
			log.Println("待更新", v)
		}
		return
	}
	if *upgrade || (!*memory && storage.AutoMigrateEnabled(*auto)) {
		if e := store.UpgradeAndLog(ctx); e != nil {
			log.Fatal(e)
		}
		if *upgrade {
			return
		}
	}
	if _, e := store.Get(ctx, "probe"); e != nil {
		log.Fatal("请先运行 npm run db:update")
	}
	service := transport.Service{Store: store, Apps: map[string]string{}, Engines: p.Registry{"wuxing": wuxing.Step, "poll": p.Vote}}
	if *managed {
		db, _ := store.MySQL()
		repo := admin.NewMySQLRepo(db)
		if !repo.Ready() {
			log.Fatal("缺少后台表或应用密钥字段，请先运行 npm run db:update")
		}
		catalog, err := admin.NewCatalog(service.Engines, admin.DefaultSpecs()...)
		if err != nil {
			log.Fatal(err)
		}
		rt := admin.NewRuntime(repo, catalog)
		apps, err := rt.Apps(ctx)
		if err != nil {
			log.Fatal("读取后台应用失败")
		}
		service.AppEngines = map[string]p.Engine{}
		for _, a := range apps {
			e, err := rt.Engine(a.Alias, a.Game)
			if err != nil {
				log.Fatal(err)
			}
			service.Apps[a.Alias] = a.Game
			service.AppEngines[a.Alias] = e
		}
		if len(service.Apps) == 0 {
			log.Fatal("后台尚未创建应用")
		}
	} else {
		entries := os.Getenv("APP_BINDINGS")
		if entries == "" {
			entries = "arena=wuxing,vote=poll"
		}
		for _, entry := range strings.Split(entries, ",") {
			a, g, _ := strings.Cut(entry, "=")
			if !p.ID.MatchString(a) || service.Engines[g] == nil || service.Apps[a] != "" {
				log.Fatal("APP_BINDINGS 无效或应用重复")
			}
			service.Apps[a] = g
		}
	}
	srv := http.Server{Addr: "127.0.0.1:8787", Handler: service.Routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	go service.Timers(ctx)
	go func() {
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		srv.Shutdown(timeout)
	}()
	log.Println("本地模拟接口 http://127.0.0.1:8787/api/info")
	if e := srv.ListenAndServe(); e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
