// Package config 从环境变量读取启动配置，只在 main 中调用（AGENTS.md 2.3）。
package config

import (
	"os"
	"path/filepath"

	"github.com/langyannb/devour-auth/internal/ros"
)

type Config struct {
	ListenAddr   string // DEVOUR_LISTEN
	DBPath       string // DEVOUR_DB
	Env          string // DEVOUR_ENV: dev | prod
	BaseURL      string // DEVOUR_BASE_URL，对外访问基址（拼专属链接等）
	AdminUser    string // DEVOUR_ADMIN_USER，仅 init-admin 使用
	AuditKeyPath string // DEVOUR_AUDIT_KEY，审计锚定私钥
	AdminHost    string // DEVOUR_ADMIN_HOST，可选；空 = 不按 Host 限制
	AgentHost    string // DEVOUR_AGENT_HOST，可选；空 = 不按 Host 限制
	NetHost      string // DEVOUR_NET_HOST，可选；空 = 不按 Host 限制
	UnbindHost   string // DEVOUR_UNBIND_HOST，可选；空 = 不按 Host 限制
	BackupDir    string // DEVOUR_BACKUP_DIR，备份目录（安全体检用）
	UpdateDir    string // DEVOUR_UPDATE_DIR，热更新包本地存储目录
	ROS          ros.Config
}

func Load() Config {
	dbPath := envOr("DEVOUR_DB", "data/app.db")
	return Config{
		ListenAddr:   envOr("DEVOUR_LISTEN", "0.0.0.0:6760"),
		DBPath:       dbPath,
		Env:          envOr("DEVOUR_ENV", "dev"),
		BaseURL:      envOr("DEVOUR_BASE_URL", ""),
		AdminUser:    envOr("DEVOUR_ADMIN_USER", "admin"),
		AuditKeyPath: envOr("DEVOUR_AUDIT_KEY", "data/audit_ed25519.key"),
		AdminHost:    envOr("DEVOUR_ADMIN_HOST", ""),
		AgentHost:    envOr("DEVOUR_AGENT_HOST", ""),
		NetHost:      envOr("DEVOUR_NET_HOST", ""),
		UnbindHost:   envOr("DEVOUR_UNBIND_HOST", ""),
		BackupDir:    envOr("DEVOUR_BACKUP_DIR", "/var/backups/devour"),
		UpdateDir:    envOr("DEVOUR_UPDATE_DIR", filepath.Join(filepath.Dir(dbPath), "updates")),
		ROS: ros.Config{
			Endpoint:  os.Getenv("DEVOUR_ROS_ENDPOINT"),
			Region:    os.Getenv("DEVOUR_ROS_REGION"),
			Bucket:    os.Getenv("DEVOUR_ROS_BUCKET"),
			AccessKey: os.Getenv("DEVOUR_ROS_ACCESS_KEY"),
			SecretKey: os.Getenv("DEVOUR_ROS_SECRET_KEY"),
		},
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
