package httpapi

import (
	"fmt"
	"net/http"

	"github.com/langyannb/devour-auth/internal/audit"
)

func scopeName(scope string) string {
	switch scope {
	case "active":
		return "已激活"
	case "unused":
		return "未使用"
	case "expired":
		return "已过期"
	case "all":
		return "全部"
	}
	return scope
}

// bulkPreview 批量操作前先看会影响多少张。
func (s *Server) bulkPreview(w http.ResponseWriter, r *http.Request) {
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	scope := r.URL.Query().Get("scope")
	total, timed, err := s.st.CountCardsByScope(r.Context(), app.ID, scope)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "范围不合法")
		return
	}
	writeData(w, map[string]any{"scope": scope, "total": total, "time_cards": timed})
}

// bulkCards 按范围批量加时/扣时/删除。写一条汇总审计。
func (s *Server) bulkCards(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scope   string `json:"scope"`
		Action  string `json:"action"` // add | subtract | delete
		Seconds int64  `json:"seconds"`
	}
	if !decode(w, r, &req) {
		return
	}
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	if req.Action != "delete" {
		if req.Seconds <= 0 || req.Seconds > 10*365*86400 {
			writeErr(w, http.StatusBadRequest, CodeBadInput, "时长不合法")
			return
		}
	}
	ctx := r.Context()
	now := s.now().Unix()
	if req.Action == "delete" {
		affected, err := s.st.DeleteCardsByScope(ctx, app.ID, req.Scope)
		if err != nil {
			writeErr(w, http.StatusBadRequest, CodeBadInput, "范围不合法")
			return
		}
		tx, err := s.st.DB().BeginTx(ctx, nil)
		if err != nil {
			internalErr(w, s.log, "批量删除失败", err)
			return
		}
		defer tx.Rollback()
		c := adminFrom(r)
		if err := audit.Append(ctx, tx, audit.Entry{
			TS: now, Actor: fmt.Sprintf("%s:%d", c.Admin.Role, c.Admin.ID),
			Action: "card.bulk_delete", Target: fmt.Sprintf("app:%d", app.ID),
			After: fmt.Sprintf(`{"scope":%q,"affected":%d}`, req.Scope, affected),
			IP:    clientIP(r),
		}); err != nil {
			internalErr(w, s.log, "批量删除审计失败", err)
			return
		}
		if err := tx.Commit(); err != nil {
			internalErr(w, s.log, "批量删除审计失败", err)
			return
		}
		writeData(w, map[string]any{
			"scope": req.Scope, "scope_name": scopeName(req.Scope),
			"action": req.Action, "affected": affected,
		})
		return
	}
	tx, err := s.st.DB().BeginTx(ctx, nil)
	if err != nil {
		internalErr(w, s.log, "批量操作失败", err)
		return
	}
	defer tx.Rollback()

	var affected int64
	switch req.Action {
	case "add":
		affected, err = s.st.BulkAddExpire(ctx, tx, app.ID, req.Scope, req.Seconds)
	case "subtract":
		affected, err = s.st.BulkSubExpire(ctx, tx, app.ID, req.Scope, req.Seconds, now)
	default:
		writeErr(w, http.StatusBadRequest, CodeBadInput, "动作不合法")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "范围不合法")
		return
	}
	c := adminFrom(r)
	after := fmt.Sprintf(`{"scope":%q,"action":%q,"seconds":%d,"affected":%d}`,
		req.Scope, req.Action, req.Seconds, affected)
	if err := audit.Append(ctx, tx, audit.Entry{
		TS:     now,
		Actor:  fmt.Sprintf("%s:%d", c.Admin.Role, c.Admin.ID),
		Action: "card.bulk_" + req.Action,
		Target: fmt.Sprintf("app:%d", app.ID),
		After:  after,
		IP:     clientIP(r),
	}); err != nil {
		internalErr(w, s.log, "批量操作失败", err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalErr(w, s.log, "批量操作失败", err)
		return
	}
	writeData(w, map[string]any{
		"scope": req.Scope, "scope_name": scopeName(req.Scope),
		"action": req.Action, "seconds": req.Seconds, "affected": affected,
	})
}
