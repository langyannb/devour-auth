package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/langyannb/devour-auth/internal/store"
)

func clientAccountJSON(a store.ClientAccount) map[string]any {
	cardIDs := a.CardIDs
	if cardIDs == nil {
		cardIDs = []int64{}
	}
	return map[string]any{
		"id": a.ID, "app_id": a.AppID, "label": a.Label, "note": a.Note,
		"card_ids": cardIDs, "card_count": a.CardCount,
		"created_at": a.CreatedAt, "updated_at": a.UpdatedAt,
	}
}

func (s *Server) listClientAccounts(w http.ResponseWriter, r *http.Request) {
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	list, total, err := s.st.ListClientAccounts(r.Context(), app.ID,
		r.URL.Query().Get("q"), int(queryInt64(r, "limit")), int(queryInt64(r, "offset")))
	if err != nil {
		internalErr(w, s.log, "查客户档案失败", err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, a := range list {
		out = append(out, clientAccountJSON(a))
	}
	writeData(w, map[string]any{"items": out, "total": total})
}

func (s *Server) createClientAccount(w http.ResponseWriter, r *http.Request) {
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	var req struct {
		Label string `json:"label"`
		Note  string `json:"note"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Label = strings.TrimSpace(req.Label)
	req.Note = strings.TrimSpace(req.Note)
	if req.Label == "" {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "档案名称必填")
		return
	}
	now := s.now().Unix()
	id, err := s.st.CreateClientAccount(r.Context(), app.ID, req.Label, req.Note, now)
	if err != nil {
		internalErr(w, s.log, "创建客户档案失败", err)
		return
	}
	_ = s.writeAudit(r.Context(), adminFrom(r), "client_account.create",
		fmt.Sprintf("client_account:%d", id), "", jsonOf(map[string]any{
			"app_id": app.ID, "label": req.Label,
		}), clientIP(r))
	writeData(w, clientAccountJSON(store.ClientAccount{
		ID: id, AppID: app.ID, Label: req.Label, Note: req.Note,
		CreatedAt: now, UpdatedAt: now,
	}))
}

func (s *Server) updateClientAccount(w http.ResponseWriter, r *http.Request) {
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "id 不合法")
		return
	}
	var req struct {
		Label string `json:"label"`
		Note  string `json:"note"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Label = strings.TrimSpace(req.Label)
	req.Note = strings.TrimSpace(req.Note)
	if req.Label == "" {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "档案名称必填")
		return
	}
	hit, err := s.st.UpdateClientAccount(r.Context(), app.ID, id, req.Label, req.Note, s.now().Unix())
	if err != nil {
		internalErr(w, s.log, "修改客户档案失败", err)
		return
	}
	if !hit {
		writeErr(w, http.StatusNotFound, CodeBadInput, "客户档案不存在")
		return
	}
	_ = s.writeAudit(r.Context(), adminFrom(r), "client_account.update",
		fmt.Sprintf("client_account:%d", id), "", jsonOf(map[string]any{
			"label": req.Label,
		}), clientIP(r))
	writeData(w, map[string]any{"id": id, "label": req.Label, "note": req.Note})
}

func (s *Server) bindCardClientAccount(w http.ResponseWriter, r *http.Request) {
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	cardID, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "卡 ID 不合法")
		return
	}
	var req struct {
		AccountID int64 `json:"account_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.AccountID <= 0 {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "请选择客户档案")
		return
	}
	if err := s.st.BindCardToClientAccount(r.Context(), app.ID, cardID,
		req.AccountID, s.now().Unix()); err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, CodeBadInput, "卡密或客户档案不存在")
			return
		}
		internalErr(w, s.log, "迁移卡密客户档案失败", err)
		return
	}
	_ = s.writeAudit(r.Context(), adminFrom(r), "client_account.bind_card",
		fmt.Sprintf("client_account:%d", req.AccountID), "",
		jsonOf(map[string]any{"card_id": cardID}), clientIP(r))
	writeData(w, map[string]any{"card_id": cardID, "account_id": req.AccountID})
}
