package httpapi

import (
	"net/http"
	"strings"
)

// hostGuard 可选的 Host 收紧：只有显式配置了某个 Host 才按它限制可达路径。
// 同源 IP 直连部署下四个 Host 全部留空，任意 Host（含 43.248.184.131:6760）都放行；
// 三端本就由路径（/admin/*、/agent/*、/v1/*、页面）和 role 参数区分。
func (s *Server) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := stripPort(r.Host)
		path := r.URL.Path

		switch {
		case s.adminHost != "" && host == s.adminHost:
			if hasAnyPrefix(path, "/agent/", "/v1/", "/open/") {
				notFound(w)
				return
			}
		case s.agentHost != "" && host == s.agentHost:
			if hasAnyPrefix(path, "/admin/", "/v1/", "/open/") {
				notFound(w)
				return
			}
		case s.unbindHost != "" && host == s.unbindHost:
			// 用户自助解绑页：只开放页面与查卡/解绑接口
			if !(path == "/" || strings.HasPrefix(path, "/assets/") ||
				path == "/favicon.ico" || strings.HasPrefix(path, "/v1/query")) {
				notFound(w)
				return
			}
		case s.isNetHost(host):
			// 客户端域：只保留客户端协议与静态页
			if hasAnyPrefix(path, "/admin/", "/agent/") {
				notFound(w)
				return
			}
		}
		// 其他 Host（IP 直连、本地 127.0.0.1 等）不限制，方便调试
		next.ServeHTTP(w, r)
	})
}

// isNetHost 支持 DEVOUR_NET_HOST 用逗号列多个域（如裸域与 www）。
func (s *Server) isNetHost(host string) bool {
	if s.netHost == "" {
		return false
	}
	for _, h := range strings.Split(s.netHost, ",") {
		if strings.TrimSpace(h) == host {
			return true
		}
	}
	return false
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func stripPort(host string) string {
	if i := strings.LastIndex(host, ":"); i > 0 {
		if strings.Count(host, ":") == 1 || strings.HasPrefix(host, "[") {
			return host[:i]
		}
	}
	return host
}

func notFound(w http.ResponseWriter) {
	writeErr(w, http.StatusNotFound, CodeBadInput, "路径不存在")
}
