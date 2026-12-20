package httpapi

import (
	"net/http"
	"regexp"

	"github.com/langyannb/devour-auth/internal/store"
)

var logSessionRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func userAccountJSON(r store.UserAccountRow) map[string]any {
	var unbound any
	if r.UnboundAt.Valid {
		unbound = r.UnboundAt.Int64
	}
	return map[string]any{
		"device_id": r.DeviceID, "card_id": r.CardID,
		"fingerprint": r.Fingerprint,
		"game_name":   r.GameName, "game_id": r.GameID,
		"kami": r.Kami, "kind": r.Kind, "status": r.Status, "expire_at": r.ExpireAt, "note": r.Note,
		"model": r.Model, "brand": r.Brand, "os": r.OS, "app_version": r.AppVersion,
		"first_seen": r.FirstSeen, "last_seen": r.LastSeen,
		"banned": r.Banned == 1, "unbound_at": unbound,
		"profile_updated_at": r.ProfileUpdatedAt,
		"log_sessions":       r.LogSessions, "crash_sessions": r.CrashSessions,
		"log_bytes": r.LogBytes, "last_log_at": r.LastLogAt,
	}
}

// listUserAccounts 账号管理列表：玩家资料 + 卡密 + 设备 + 日志摘要。
func (s *Server) listUserAccounts(w http.ResponseWriter, r *http.Request) {
	list, total, err := s.st.ListUserAccounts(r.Context(), effectiveAppID(r),
		r.URL.Query().Get("q"), int(queryInt64(r, "limit")), int(queryInt64(r, "offset")))
	if err != nil {
		internalErr(w, s.log, "查用户账号失败", err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, row := range list {
		out = append(out, userAccountJSON(row))
	}
	writeData(w, map[string]any{"items": out, "total": total})
}

// userLogSessions 某台设备上报过的日志会话列表。
func (s *Server) userLogSessions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "id 不合法")
		return
	}
	if !s.deviceAllowed(w, r, id) {
		return
	}
	list, err := s.st.ListClientLogSessions(r.Context(), id)
	if err != nil {
		internalErr(w, s.log, "查日志会话失败", err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, l := range list {
		out = append(out, map[string]any{
			"session": l.Session, "kind": l.Kind, "chunks": l.Chunks, "bytes": l.Bytes,
			"first_at": l.FirstAt, "last_at": l.LastAt,
		})
	}
	writeData(w, map[string]any{"items": out})
}

// userLogContent 某个会话的完整日志文本。
func (s *Server) userLogContent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "id 不合法")
		return
	}
	if !s.deviceAllowed(w, r, id) {
		return
	}
	session := r.PathValue("session")
	if !logSessionRe.MatchString(session) {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "session 不合法")
		return
	}
	content, err := s.st.ClientLogContent(r.Context(), id, session)
	if err != nil {
		internalErr(w, s.log, "读日志失败", err)
		return
	}
	if content == "" {
		writeErr(w, http.StatusNotFound, CodeBadInput, "日志不存在")
		return
	}
	writeData(w, map[string]any{
		"device_id": id, "session": session, "content": content, "bytes": len(content),
	})
}
