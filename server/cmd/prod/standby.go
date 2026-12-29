package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"livegame/internal/admin"
)

func enabledAppIDs(apps []admin.App) string {
	var ids []string
	for _, app := range apps {
		if app.Enabled && app.OfficialAppID != "" {
			ids = append(ids, app.OfficialAppID)
		}
	}
	return strings.Join(ids, ",")
}

func standbyHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" && r.Method == http.MethodGet {
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Error(w, "game not ready", http.StatusServiceUnavailable)
}

// 待命时不创建平台客户端，不接收回调或启动投递任务。
func standby(ctx context.Context, reason string) error {
	addr := os.Getenv("LG_LISTEN")
	if addr == "" {
		addr = ":8000"
	}
	srv := &http.Server{
		Addr: addr, Handler: http.HandlerFunc(standbyHandler),
		ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: time.Minute,
	}
	log.Printf("游戏服务待命：%s", reason)
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
