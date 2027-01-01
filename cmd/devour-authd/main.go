package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/langyannb/devour-auth/internal/audit"
	"github.com/langyannb/devour-auth/internal/config"
	"github.com/langyannb/devour-auth/internal/httpapi"
	"github.com/langyannb/devour-auth/internal/ros"
	"github.com/langyannb/devour-auth/internal/store"
	"github.com/langyannb/devour-auth/internal/webhook"
	"github.com/langyannb/devour-auth/internal/webui"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	var err error
	switch cmd {
	case "check-ros":
		err = checkROS()
	case "serve":
		err = run()
	case "init-admin":
		err = runInitAdmin(config.Load())
	case "verify-audit":
		err = runVerifyAudit(config.Load())
	case "anchor":
		err = runAnchor(config.Load())
	case "seed":
		err = runSeed(config.Load())
	case "bills":
		month := ""
		if len(os.Args) > 2 {
			month = os.Args[2]
		}
		err = runBills(config.Load(), month)
	case "reset-admin":
		name := ""
		if len(os.Args) > 2 {
			name = os.Args[2]
		}
		err = runResetAdmin(config.Load(), name)
	case "rollup":
		day := ""
		if len(os.Args) > 2 {
			day = os.Args[2]
		}
		err = runRollup(config.Load(), day)
	default:
		fmt.Fprintf(os.Stderr, "用法: %s [serve|check-ros|init-admin|verify-audit|anchor|seed|bills [YYYY-MM]|reset-admin <新用户名>|rollup [YYYY-MM-DD]]\n", os.Args[0])
		os.Exit(2)
	}

	if err != nil {
		slog.Error("退出", "err", err)
		os.Exit(1)
	}
}

func checkROS() error {
	c, err := ros.New(config.Load().ROS)
	if err != nil {
		return err
	}
	if c == nil {
		return errors.New("未配置雨云 ROS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, prefix := range []string{ros.Staging, ros.Objects} {
		if err := c.CheckPublic(ctx, prefix); err != nil {
			return err
		}
	}
	slog.Info("雨云 ROS 临时区及发布区匿名可读、签名写入与删除检查通过")
	return nil
}

func run() error {
	cfg := config.Load()
	log := newLogger(cfg.Env)
	objects, err := ros.New(cfg.ROS)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if dir := filepath.Dir(cfg.DBPath); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(cfg.UpdateDir, 0o700); err != nil {
		return err
	}

	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	// 幂等兜底：老库或空库也要有首个应用。
	if _, err := st.EnsureApp(ctx, "devour", "Devour", time.Now().Unix()); err != nil {
		return err
	}

	priv, err := audit.LoadOrCreateKey(cfg.AuditKeyPath)
	if err != nil {
		return err
	}
	startAnchoring(ctx, st.DB(), priv, log)
	startRollup(ctx, st, log)

	srv := &http.Server{
		Addr: cfg.ListenAddr,
		Handler: httpapi.New(st, log, httpapi.Options{
			Env:        cfg.Env,
			BaseURL:    cfg.BaseURL,
			Static:     webui.FS(),
			TicketKey:  priv,
			AdminHost:  cfg.AdminHost,
			AgentHost:  cfg.AgentHost,
			NetHost:    cfg.NetHost,
			UnbindHost: cfg.UnbindHost,
			BackupDir:  cfg.BackupDir,
			DBPath:     cfg.DBPath,
			ListenAddr: cfg.ListenAddr,
			UpdateDir:  cfg.UpdateDir,
			Objects:    objects,
			Notifier:   webhook.New(st, log),
		}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("监听起来", "addr", cfg.ListenAddr, "db", cfg.DBPath, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("收到退出信号，开始优雅关闭")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func newLogger(env string) *slog.Logger {
	if env == "prod" {
		return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
