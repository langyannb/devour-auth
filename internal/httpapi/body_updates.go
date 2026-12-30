package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
	storage := filepath.Base(release.Artifact.StorageName)
	if storage == "" || storage != release.Artifact.StorageName {
		internalErr(w, s.log, "本体包路径非法", fmt.Errorf("invalid storage name"))
		return
	}
	f, err := os.Open(filepath.Join(s.updateDir, storage))
	if err != nil {
		internalErr(w, s.log, "打开本体包失败", err)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		internalErr(w, s.log, "读取本体包信息失败", err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Devour-Sha256", release.Artifact.SHA256)
	w.Header().Set("X-Devour-Version", release.Version)
	w.Header().Set("X-Devour-Channel", release.Channel)
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(release.Artifact.FileName)))
	http.ServeContent(w, r, release.Artifact.FileName, stat.ModTime(), f)
}
