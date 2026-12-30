package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/langyannb/devour-auth/internal/auth"
	"github.com/langyannb/devour-auth/internal/config"
	"github.com/langyannb/devour-auth/internal/store"
)

// runInitAdmin 建首个管理账号。密码直接从 stdin 读，不生成随机密码或 TOTP。
func runInitAdmin(cfg config.Config) error {
	ctx := context.Background()
	if dir := filepath.Dir(cfg.DBPath); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}

	n, err := st.AdminCount(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("已有 %d 个管理账号，拒绝覆盖（如需重置请手工处理 admins 表）", n)
	}

	sc := bufio.NewScanner(os.Stdin)
	if !sc.Scan() {
		return fmt.Errorf("没有从 stdin 读到密码")
	}
	pass := strings.TrimSpace(sc.Text())
	if len(pass) < auth.MinPasswordLen {
		return fmt.Errorf("密码至少 %d 位", auth.MinPasswordLen)
	}
	passHash, err := auth.HashPassword(pass)
	if err != nil {
		return err
	}

	if _, err := st.CreateAdmin(ctx, cfg.AdminUser, passHash, "admin", "", 0, time.Now().Unix()); err != nil {
		return err
	}
	// 首个应用：表结构支持多个，当前只有 devour（design.md 第 3 节）。
	if _, err := st.EnsureApp(ctx, "devour", "Devour", time.Now().Unix()); err != nil {
		return err
	}

	fmt.Printf("已创建管理员：%s\n", cfg.AdminUser)
	return nil
}
