// prod 是生产环境玩法服务。只读取进程环境变量，不加载 server/.env，不包含本地模拟接口。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"livegame/internal/admin"
	"livegame/internal/douyin"
	"livegame/internal/douyin/credential"
	"livegame/internal/douyin/openapi"
	"livegame/internal/fulfillment"
	p "livegame/internal/platform"
	"livegame/internal/prod"
	"livegame/internal/storage"
	"livegame/internal/wuxing"
)

func main() {
	log.SetOutput(prod.RedactingWriter(os.Stderr))
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	initArena := flag.Bool("init-arena", false, "create the initial wuxing app and exit")
	migrate := flag.String("migrate", "", "status | up | down")
	version := flag.String("version", "", "version to roll back")
	confirm := flag.Bool("backup-confirmed", false, "confirm a backup exists before rollback")
	flag.Parse()

	if os.Getenv("REDIS_ADDR") == "" && os.Getenv("REDIS_ADDRESS") != "" {
		os.Setenv("REDIS_ADDR", os.Getenv("REDIS_ADDRESS"))
		if os.Getenv("REDIS_DB") == "" {
			os.Setenv("REDIS_DB", "0")
		}
	}
	store, err := storage.Connect()
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := store.Check(ctx); err != nil {
		return err
	}

	switch *migrate {
	case "":
	case "status":
		todo, err := store.Pending(ctx)
		for _, v := range todo {
			log.Println("待更新", v)
		}
		return err
	case "up":
		return store.UpgradeAndLog(ctx)
	case "down":
		if !*confirm || *version == "" {
			return errors.New("回滚需要 -version 和 -backup-confirmed")
		}
		return store.Rollback(ctx, *version)
	default:
		return errors.New("-migrate 只能是 status、up 或 down")
	}

	todo, err := store.Pending(ctx)
	if err != nil {
		return err
	}
	if len(todo) > 0 {
		return fmt.Errorf("数据库尚未迁移：%s", strings.Join(todo, ","))
	}
	fromAdmin := os.Getenv("LG_APP_SOURCE") == "admin"
	if fromAdmin && *initArena {
		return errors.New("请在运营后台创建应用并填写官方 AppID")
	}
	if os.Getenv("LG_ALLOW_PLATFORM") != "1" {
		if fromAdmin && os.Getenv("LG_ALLOW_PLATFORM") == "0" {
			return standby(ctx, "平台访问已关闭，配置完成后设置 LG_ALLOW_PLATFORM=1 并重建 game 容器")
		}
		return errors.New("未授权访问平台：确认配置后设置 LG_ALLOW_PLATFORM=1")
	}
	db, _ := store.MySQL()
	engines := p.Registry{"wuxing": wuxing.Step, "poll": p.Vote}
	catalog, err := admin.NewCatalog(engines, admin.DefaultSpecs()...)
	if err != nil {
		return err
	}
	rt := admin.NewRuntime(admin.NewMySQLRepo(db), catalog)
	list, err := rt.Apps(ctx)
	if err != nil {
		return errors.New("读取后台应用失败")
	}
	lookup := os.Getenv
	if fromAdmin {
		ids := enabledAppIDs(list)
		if ids == "" {
			return standby(ctx, "请在运营后台填写官方 AppID、启用应用并重启 game")
		}
		if missing := missingAppSecrets(list); missing != "" {
			return standby(ctx, "请在运营后台为应用 "+missing+" 填写 AppSecret 和推送签名密钥，然后重启 game")
		}
		lookup = func(name string) string {
			if name == "DOUYIN_APP_IDS" {
				return ids
			}
			return os.Getenv(name)
		}
	}
	cred, err := credential.LoadConfig(lookup)
	if err != nil {
		return err
	}
	if cred.Mode == credential.ModeDisabled {
		return errors.New("需要配置 DOUYIN_CREDENTIAL_MODE")
	}
	mode := os.Getenv("LG_CALLBACK_MODE")
	if mode == "" {
		mode = prod.CallbackSignature
	}
	if mode == prod.CallbackCloud && cred.Mode != credential.ModeManaged {
		return errors.New("cloud 回调模式只能在抖音云托管模式下使用")
	}
	caps, err := parseCaps(os.Getenv("LG_CAPABILITIES"))
	if err != nil {
		return err
	}
	var pushSecrets map[string]string
	if fromAdmin {
		appSecrets, secrets := adminAppSecrets(list)
		if err := cred.SetAppSecrets(appSecrets); err != nil {
			return err
		}
		pushSecrets = secrets
		if mode == prod.CallbackSignature {
			for _, id := range cred.AppIDs {
				if pushSecrets[id] == "" {
					return errors.New("缺少应用的推送密钥")
				}
			}
		}
	} else {
		pushSecrets, err = loadPushSecrets(os.Getenv("DOUYIN_PUSH_SECRETS_FILE"), cred.AppIDs, mode)
		if err != nil {
			return err
		}
	}

	if *initArena {
		if len(cred.AppIDs) != 1 {
			return errors.New("初始化需要一个官方应用 ID")
		}
		return admin.InitArena(ctx, admin.NewMySQLRepo(db), catalog, cred.AppIDs[0])
	}
	allowed := map[string]bool{}
	for _, id := range cred.AppIDs {
		allowed[id] = true
	}
	var apps []prod.App
	games := map[string]fulfillment.Game{}
	for _, a := range list {
		if !a.Enabled || !allowed[a.OfficialAppID] {
			continue
		}
		engine, err := rt.Engine(a.Alias, a.Game)
		if err != nil {
			return err
		}
		game, err := rt.FulfillmentGame(a.Alias, a.Game)
		if err != nil {
			return err
		}
		games[a.OfficialAppID] = game
		apps = append(apps, prod.App{Alias: a.Alias, Game: a.Game, Engine: engine,
			Douyin: douyin.AppConfig{AppID: a.OfficialAppID, PushSecret: pushSecrets[a.OfficialAppID], Caps: caps}})
	}
	if len(apps) == 0 {
		return errors.New("没有已启用且绑定官方应用标识的后台应用")
	}

	client, err := openapi.Open(cred, store.Redis(), true)
	if err != nil {
		return err
	}
	repo, err := fulfillment.NewMySQLRepo(store)
	if err != nil {
		return err
	}
	var teams *prod.TeamQueue
	if raw := os.Getenv("LG_TEAM_GROUPS"); raw != "" {
		groups := map[string]prod.Groups{}
		if json.Unmarshal([]byte(raw), &groups) != nil || len(groups) == 0 || (!fromAdmin && os.Getenv("DOUYIN_PUSH_SECRETS_FILE") == "") {
			return errors.New("请配置有效 LG_TEAM_GROUPS 与回调签名密钥")
		}
		for alias, g := range groups {
			found := false
			for i := range apps {
				if apps[i].Alias == alias && apps[i].Game == "wuxing" && g.Valid() {
					apps[i].Groups = g
					found = true
				}
			}
			if !found {
				return errors.New("选队配置需要已启用的五行擂台和两个不同阵营")
			}
		}
		teams = &prod.TeamQueue{DB: db, Groups: groups, Send: client.SendTeam}
		store.OnWrite = teams.Host
		repo.OnApplied = teams.Applied
	}
	var reporter fulfillment.Reporter
	if os.Getenv("LG_FULFILLMENT_REPORT") == "1" {
		reporter = client.Reporter()
	}
	fs, err := fulfillment.NewService(repo, games, reporter, fulfillment.Options{Follow: caps.Follow})
	if err != nil {
		return err
	}
	srv, err := prod.New(prod.Options{Teams: teams, Store: store, Fulfillment: fs, Platform: client, Apps: apps,
		CallbackMode: mode, TrustProxy: os.Getenv("LG_TRUST_PROXY") == "1"})
	if err != nil {
		return err
	}

	addr := os.Getenv("LG_LISTEN")
	if addr == "" {
		addr = ":8000"
	}
	hs := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}

	work, cancelWork := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	if teams != nil {
		wg.Add(1)
		go func() { defer wg.Done(); teams.Run(work) }()
	}
	wg.Add(2)
	go func() { defer wg.Done(); srv.Timers(work) }()
	go func() {
		defer wg.Done()
		fs.Run(work, time.Second, func(err error) {
			if work.Err() == nil {
				log.Printf("履约后台任务失败 %T", err)
			}
		})
	}()

	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	log.Printf("生产玩法服务已启动 %s，应用 %d 个", addr, len(apps))
	select {
	case err := <-errc:
		cancelWork()
		wg.Wait()
		return err
	case <-ctx.Done():
	}
	log.Println("开始停机")
	srv.Drain()
	time.Sleep(drainDelay())
	sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err = hs.Shutdown(sctx)
	cancelWork()
	wg.Wait()
	log.Println("停机完成")
	return err
}

func drainDelay() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("LG_DRAIN_DELAY")); err == nil && d >= 0 && d <= time.Minute {
		return d
	}
	return 3 * time.Second
}

func parseCaps(v string) (douyin.Capabilities, error) {
	var c douyin.Capabilities
	for _, f := range strings.Split(v, ",") {
		switch strings.TrimSpace(f) {
		case "":
		case "comment":
			c.Comment = true
		case "follow":
			c.Follow = true
		case "like":
			c.Like = true
		case "gift":
			c.Gift = true
		default:
			return c, fmt.Errorf("不支持的能力 %q", f)
		}
	}
	if !c.Comment && !c.Like && !c.Gift && !c.Follow {
		return c, errors.New("LG_CAPABILITIES 至少开启一项")
	}
	return c, nil
}

func loadPushSecrets(file string, ids []string, mode string) (map[string]string, error) {
	out := map[string]string{}
	if file == "" {
		if mode == prod.CallbackCloud {
			// 内网回调由来源头校验，这里只满足配置结构要求。
			for _, id := range ids {
				out[id] = "unused-cloud-callback"
			}
			return out, nil
		}
		return nil, errors.New("需要 DOUYIN_PUSH_SECRETS_FILE")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, errors.New("无法读取 DOUYIN_PUSH_SECRETS_FILE")
	}
	if json.Unmarshal(b, &out) != nil {
		return nil, errors.New("DOUYIN_PUSH_SECRETS_FILE 格式无效")
	}
	for _, id := range ids {
		if out[id] == "" {
			return nil, errors.New("缺少应用的推送密钥")
		}
	}
	return out, nil
}
