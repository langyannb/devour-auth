package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/langyannb/devour-auth/internal/ros"
	"github.com/langyannb/devour-auth/internal/store"
)

type pendingUpload struct {
	app, session, size int64
	filename           string
	expires            time.Time
}

func (s *Server) prepareUpdate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, 400, CodeBadInput, "应用不存在")
		return
	}
	var req struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Size < 20 || req.Size > ros.MaxSize || !strings.HasSuffix(strings.ToLower(req.Name), ".so") ||
		len(req.Name) > 255 || strings.ContainsAny(req.Name, "/\\\"\r\n") {
		writeErr(w, 400, CodeBadInput, "请上传不超过 64 MB 的 .so 文件")
		return
	}
	if s.objects == nil {
		writeData(w, map[string]string{"storage": "local"})
		return
	}
	session := adminFrom(r).Session.ID
	if !s.lim.Allow(fmt.Sprintf("ros:%d", session), 20, time.Minute) {
		writeErr(w, 429, CodeRateLimited, "上传过于频繁")
		return
	}
	if err := s.checkBucket(r.Context()); err != nil {
		internalErr(w, s.log, "雨云私有桶检查失败", err)
		return
	}
	id, err := newUpdateStorageName()
	if err != nil {
		internalErr(w, s.log, "准备上传失败", err)
		return
	}
	signed, err := s.objects.Presign(r.Context(), ros.Staging+id, req.Size)
	if err != nil {
		internalErr(w, s.log, "生成直传地址失败", err)
		return
	}
	p := &pendingUpload{app.ID, session, req.Size, req.Name, s.now().Add(12 * time.Minute)}
	s.uploads.Store(id, p)
	time.AfterFunc(13*time.Minute, func() {
		s.uploads.CompareAndDelete(id, p)
		// A replay can recreate only the temporary object until the URL expires.
		s.cleanupObject(ros.Staging + id)
	})
	writeData(w, map[string]string{"storage": "ros", "upload_id": id, "url": signed})
}

func (s *Server) checkBucket(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for _, prefix := range []string{ros.Staging, ros.Objects} {
		if err := s.objects.CheckPrivate(ctx, prefix); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) cleanupObject(key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := s.objects.Delete(ctx, key); err != nil {
		s.log.Warn("清理雨云更新包失败", "err", err)
	}
}

func (s *Server) takeUpload(r *http.Request, id string, app int64) *pendingUpload {
	v, ok := s.uploads.Load(id)
	if !ok {
		return nil
	}
	p := v.(*pendingUpload)
	if p.app != app || p.session != adminFrom(r).Session.ID || !s.now().Before(p.expires) ||
		!s.uploads.CompareAndDelete(id, p) {
		return nil
	}
	return p
}

func (s *Server) verifyObject(ctx context.Context, key string, size int64) (string, error) {
	res, err := s.objects.Get(ctx, key, "")
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength != size {
		return "", errors.New("雨云文件大小不符")
	}
	h := sha256.New()
	if err := validateELFReader(io.TeeReader(res.Body, h)); err != nil {
		return "", err
	}
	n, err := io.Copy(h, io.LimitReader(res.Body, size-20+1))
	if err != nil || n != size-20 {
		return "", errors.New("雨云文件不完整")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func artifactHeaders(w http.ResponseWriter, release store.UpdateRelease) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Devour-Sha256", release.Artifact.SHA256)
	w.Header().Set("X-Devour-Version", release.Version)
	w.Header().Set("X-Devour-Channel", release.Channel)
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(release.Artifact.FileName)))
}

func (s *Server) serveObject(w http.ResponseWriter, r *http.Request, release store.UpdateRelease) {
	if s.objects == nil {
		writeErr(w, 503, CodeInternal, "未配置对象存储")
		return
	}
	res, err := s.objects.Get(r.Context(), release.Artifact.StorageName, r.Header.Get("Range"))
	if err != nil {
		internalErr(w, s.log, "下载雨云更新包失败", err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == 416 {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", release.Artifact.SizeBytes))
		w.WriteHeader(416)
		return
	}
	if (res.StatusCode != 200 && res.StatusCode != 206) || res.ContentLength <= 0 ||
		res.ContentLength > release.Artifact.SizeBytes ||
		(res.StatusCode == 200 && res.ContentLength != release.Artifact.SizeBytes) ||
		(res.StatusCode == 206 && (r.Header.Get("Range") == "" || res.Header.Get("Content-Range") == "")) {
		writeErr(w, 502, CodeInternal, "雨云更新包响应异常")
		return
	}
	artifactHeaders(w, release)
	for _, name := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if value := res.Header.Get(name); value != "" {
			w.Header().Set(name, value)
		}
	}
	w.WriteHeader(res.StatusCode)
	if r.Method != http.MethodHead {
		if _, err := io.CopyN(w, res.Body, res.ContentLength); err != nil {
			s.log.Warn("更新包传输中断", "release_id", release.ID)
		}
	}
}
