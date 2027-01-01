package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/langyannb/devour-auth/internal/store"
)

func bodyDevice(r *http.Request) (string, bool) {
	device := r.Header.Get("X-Devour-Device")
	return device, validDeviceFingerprint(device)
}

func (s *Server) resolveBodyUpdate(w http.ResponseWriter, r *http.Request) {
	device, ok := bodyDevice(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "缺少有效设备码")
		return
	}
	if !s.lim.Allow("body:resolve:"+clientIP(r), 240, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, CodeRateLimited, "操作过于频繁")
		return
	}
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	release, err := s.st.ResolveUpdateRelease(r.Context(), app.ID, device, "body")
	if errors.Is(err, store.ErrNotFound) {
		writeData(w, map[string]any{"release": nil})
		return
	}
	if err != nil {
		internalErr(w, s.log, "解析本体更新失败", err)
		return
	}
	writeData(w, map[string]any{"release": updateReleaseJSON(release)})
}

func (s *Server) downloadBodyUpdate(w http.ResponseWriter, r *http.Request) {
	device, ok := bodyDevice(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "缺少有效设备码")
		return
	}
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	id, valid := pathID(r)
	if !valid {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "id 不合法")
		return
	}
	release, err := s.st.UpdateReleaseAccessible(r.Context(), app.ID, device, id, "body")
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, CodeBadInput, "本体包不存在或当前设备无权下载")
		return
	}
	if err != nil {
		internalErr(w, s.log, "查询本体包失败", err)
		return
	}
	s.serveArtifact(w, r, release)
}
