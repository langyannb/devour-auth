package httpapi

import (
	"net"
	"net/http"
	"strings"
)

// requestIsSecure 判断请求是否走 HTTPS：直连看 TLS，本机反代才信任 X-Forwarded-Proto。
// HTTP 直连时必须返回 false，否则浏览器会拒收带 Secure 的会话 cookie。
func requestIsSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	}
	return false
}
