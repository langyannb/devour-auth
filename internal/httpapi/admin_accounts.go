package httpapi

import (
	"fmt"
	"net/http"

	"github.com/langyannb/devour-auth/internal/auth"
	"github.com/langyannb/devour-auth/internal/store"
)

func accountRow(a store.AdminAccount) map[string]any {
	return map[string]any{
		"id": a.ID, "username": a.Username, "role": a.Role,
		"ip_allow":     a.IPAllow,
		"locked_until": a.LockedUntil,
		"created_at":   a.CreatedAt, "app_id": a.AppID,
	}
}

func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListAdminAccounts(r.Context())
	if err != nil {
		internalErr(w, s.log, "查账号失败", err)
		return
	}
	scope := adminScopeID(r)
	out := make([]map[string]any, 0, len(list))
	for _, a := range list {
		if scope > 0 && a.AppID != scope {
			continue
		}
		out = append(out, accountRow(a))
	}
	writeData(w, out)
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
		AppID    int64  `json:"app_id"` // 0 = 全局，>0 = 只能管理这个应用
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Username == "" {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "用户名必填")
		return
	}
	if req.Role != "admin" && req.Role != "operator" {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "role 需为 admin 或 operator")
		return
	}
	password := req.Password
	if password == "" {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "密码必填")
		return
	}
	if len(password) < auth.MinPasswordLen {
		writeErr(w, http.StatusBadRequest, CodeBadInput, fmt.Sprintf("密码至少 %d 位", auth.MinPasswordLen))
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		internalErr(w, s.log, "哈希失败", err)
		return
	}
	if scope := adminScopeID(r); scope > 0 {
		req.AppID = scope
	}
	if req.AppID > 0 {
		if _, err := s.st.AppByID(ctx, req.AppID); err != nil {
			writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
			return
		}
	}
	id, err := s.st.CreateAdmin(ctx, req.Username, hash, req.Role, "", req.AppID, s.now().Unix())
	if err != nil {
		writeErr(w, http.StatusConflict, CodeBadInput, "用户名已存在")
		return
	}
	c := adminFrom(r)
	_ = s.writeAudit(ctx, c, "admin.create", fmt.Sprintf("admin:%d", id), "",
		fmt.Sprintf(`{"username":%q,"role":%q,"app_id":%d}`, req.Username, req.Role, req.AppID), clientIP(r))

	writeData(w, map[string]any{
		"id": id, "username": req.Username, "role": req.Role, "app_id": req.AppID,
	})
}

func (s *Server) resetAccountPassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "id 不合法")
		return
	}
	a, err := s.st.AdminByID(ctx, id)
	if err != nil || (adminScopeID(r) > 0 && a.AppID != adminScopeID(r)) {
		writeErr(w, http.StatusNotFound, CodeBadInput, "账号不存在")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if len(req.Password) < auth.MinPasswordLen {
		writeErr(w, http.StatusBadRequest, CodeBadInput,
			fmt.Sprintf("密码至少 %d 位", auth.MinPasswordLen))
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		internalErr(w, s.log, "哈希失败", err)
		return
	}
	if err := s.st.SetAdminCredentials(ctx, id, a.Username, hash); err != nil {
		internalErr(w, s.log, "更新密码失败", err)
		return
	}
	_ = s.st.ClearRecoveryCodes(ctx, id)
	// 踢掉该账号的旧会话
	n, _ := s.st.RevokeAllAdminSessions(ctx, id, s.now().Unix())

	c := adminFrom(r)
	_ = s.writeAudit(ctx, c, "admin.reset_password", fmt.Sprintf("admin:%d", id), "", `{}`, clientIP(r))
	writeData(w, map[string]any{
		"username": a.Username, "revoked_sessions": n,
	})
}
