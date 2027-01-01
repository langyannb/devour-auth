package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/langyannb/devour-auth/internal/auth"
	"github.com/langyannb/devour-auth/internal/ros"
	"github.com/langyannb/devour-auth/internal/store"
)

func (s *Server) clientUpdateContext(w http.ResponseWriter, r *http.Request) (store.Card, store.Device, bool) {
	token := bearer(r)
	if token == "" {
		writeErr(w, http.StatusUnauthorized, CodeUnauthorized, "缺少访问令牌")
		return store.Card{}, store.Device{}, false
	}
	if !s.lim.Allow("client:update:"+auth.HashToken(token)[:24], 120, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, CodeRateLimited, "操作过于频繁")
		return store.Card{}, store.Device{}, false
	}
	session, card, err := s.clients.SessionCard(r.Context(), token)
	if err != nil {
		s.writeAPIError(w, err)
		return store.Card{}, store.Device{}, false
	}
	device, err := s.st.DeviceByID(r.Context(), session.DeviceID)
	if err != nil {
		s.writeAPIError(w, err)
		return store.Card{}, store.Device{}, false
	}
	return card, device, true
}

func (s *Server) resolveClientUpdate(w http.ResponseWriter, r *http.Request) {
	card, device, ok := s.clientUpdateContext(w, r)
	if !ok {
		return
	}
	release, err := s.st.ResolveUpdateRelease(r.Context(), card.AppID, device.Fingerprint, "plugin")
	if errors.Is(err, store.ErrNotFound) {
		writeData(w, map[string]any{"release": nil})
		return
	}
	if err != nil {
		internalErr(w, s.log, "解析客户端热更新失败", err)
		return
	}
	writeData(w, map[string]any{"release": updateReleaseJSON(release)})
}

func (s *Server) downloadClientUpdate(w http.ResponseWriter, r *http.Request) {
	card, device, ok := s.clientUpdateContext(w, r)
	if !ok {
		return
	}
	id, valid := pathID(r)
	if !valid {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "id 不合法")
		return
	}
	release, err := s.st.UpdateReleaseAccessible(r.Context(), card.AppID,
		device.Fingerprint, id, "plugin")
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, CodeBadInput, "更新包不存在或当前账号无权下载")
		return
	}
	if err != nil {
		internalErr(w, s.log, "查询更新包失败", err)
		return
	}
	s.serveArtifact(w, r, release)
}

func (s *Server) serveArtifact(w http.ResponseWriter, r *http.Request, release store.UpdateRelease) {
	if strings.HasPrefix(release.Artifact.StorageName, ros.Objects) {
		s.serveObject(w, r, release)
		return
	}
	storage := filepath.Base(release.Artifact.StorageName)
	if storage == "." || storage == ".." || storage != release.Artifact.StorageName {
		internalErr(w, s.log, "安装包路径非法", fmt.Errorf("invalid storage name"))
		return
	}
	path := filepath.Join(s.updateDir, storage)
	f, err := os.Open(path)
	if err != nil {
		internalErr(w, s.log, "打开更新包失败", err)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		internalErr(w, s.log, "读取更新包信息失败", err)
		return
	}
	artifactHeaders(w, release)
	http.ServeContent(w, r, release.Artifact.FileName, stat.ModTime(), f)
}
