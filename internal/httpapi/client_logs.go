package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/langyannb/devour-auth/internal/auth"
	"github.com/langyannb/devour-auth/internal/clientauth"
)

// clientLogs 客户端日志与玩家资料上报（/v1/logs，Bearer access）。
func (s *Server) clientLogs(w http.ResponseWriter, r *http.Request) {
	tok := bearer(r)
	if tok == "" {
		writeErr(w, http.StatusUnauthorized, CodeUnauthorized, "缺少访问令牌")
		return
	}
	// 每个令牌每分钟最多 480 块：客户端每轮最多 4 块、约 1 秒一轮，留足余量。
	if !s.lim.Allow("client:logs:"+auth.HashToken(tok)[:24], 480, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, CodeRateLimited, "操作过于频繁")
		return
	}
	var req clientauth.LogReport
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "请求格式错误")
		return
	}
	if err := s.clients.ReportLogs(r.Context(), tok, req); err != nil {
		s.writeAPIError(w, err)
		return
	}
	writeData(w, map[string]any{"stored": true})
}
