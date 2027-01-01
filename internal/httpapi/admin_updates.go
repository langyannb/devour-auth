package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/langyannb/devour-auth/internal/ros"
	"github.com/langyannb/devour-auth/internal/store"
)

const (
	maxUpdateArtifactBytes = ros.MaxSize
	maxMultipartOverhead   = 1 << 20
)

func updateReleaseJSON(r store.UpdateRelease) map[string]any {
	storage := "local"
	if strings.HasPrefix(r.Artifact.StorageName, ros.Objects) {
		storage = "ros"
	}
	targets := r.TargetFingerprints
	if targets == nil {
		targets = []string{}
	}
	return map[string]any{
		"id": r.ID, "app_id": r.AppID, "artifact_id": r.ArtifactID,
		"component": r.Artifact.Component,
		"storage":   storage,
		"channel":   r.Channel, "version": r.Version, "notes": r.Notes,
		"min_host_version": r.MinHostVersion, "required": r.Required,
		"active": r.Active, "target_fingerprints": targets,
		"file_name": r.Artifact.FileName, "file_size": r.Artifact.SizeBytes,
		"sha256": r.Artifact.SHA256, "created_at": r.CreatedAt,
	}
}

func (s *Server) listUpdateReleases(w http.ResponseWriter, r *http.Request) {
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	list, err := s.st.ListUpdateReleases(r.Context(), app.ID)
	if err != nil {
		internalErr(w, s.log, "查热更新发布失败", err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, release := range list {
		out = append(out, updateReleaseJSON(release))
	}
	writeData(w, out)
}

func validUpdateVersion(text string) bool {
	if text == "" || len(text) > 40 {
		return false
	}
	for _, c := range text {
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') || c == '.' || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func validDeviceFingerprint(value string) bool {
	if len(value) < 8 || len(value) > 128 {
		return false
	}
	for _, c := range value {
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') || c == '-' || c == '_' || c == ':' {
			continue
		}
		return false
	}
	return true
}

func parseTargetFingerprints(raw string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if !validDeviceFingerprint(item) {
			return nil, fmt.Errorf("目标设备码不合法")
		}
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out, nil
}

func newUpdateStorageName() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]) + ".so", nil
}

func validateAarch64ELF(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return validateELFReader(f)
}

func validateELFReader(f io.Reader) error {
	var header [20]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return fmt.Errorf("安装包过短")
	}
	if !bytes.Equal(header[:4], []byte{0x7f, 'E', 'L', 'F'}) ||
		header[4] != 2 || header[5] != 1 ||
		header[18] != 0xb7 || header[19] != 0 {
		return fmt.Errorf("安装包不是 ARM64 ELF")
	}
	return nil
}

func (s *Server) uploadUpdateRelease(w http.ResponseWriter, r *http.Request) {
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpdateArtifactBytes+maxMultipartOverhead)
	reader, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "请使用表单上传安装包")
		return
	}
	if err := os.MkdirAll(s.updateDir, 0o700); err != nil {
		internalErr(w, s.log, "创建更新包目录失败", err)
		return
	}

	fields := map[string]string{}
	storageName, err := newUpdateStorageName()
	if err != nil {
		internalErr(w, s.log, "生成安装包文件名失败", err)
		return
	}
	tempPath := filepath.Join(s.updateDir, "."+storageName+".part")
	finalPath := filepath.Join(s.updateDir, storageName)
	saved := false
	cloud := false
	defer func() {
		_ = os.Remove(tempPath)
		if !saved {
			if cloud {
				s.cleanupObject(storageName)
			} else {
				_ = os.Remove(finalPath)
			}
		}
	}()

	var originalName string
	var size int64
	var digest string
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, CodeBadInput, "上传内容不完整")
			return
		}
		name := part.FormName()
		if name == "artifact" {
			if saved || digest != "" {
				part.Close()
				writeErr(w, http.StatusBadRequest, CodeBadInput, "只能上传一个安装包")
				return
			}
			originalName = filepath.Base(part.FileName())
			if !strings.HasSuffix(strings.ToLower(originalName), ".so") {
				part.Close()
				writeErr(w, http.StatusBadRequest, CodeBadInput, "安装包必须是 .so 文件")
				return
			}
			out, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				part.Close()
				internalErr(w, s.log, "创建安装包文件失败", err)
				return
			}
			hash := sha256.New()
			n, copyErr := io.Copy(io.MultiWriter(out, hash),
				io.LimitReader(part, maxUpdateArtifactBytes+1))
			closeErr := out.Close()
			part.Close()
			if copyErr != nil || closeErr != nil {
				internalErr(w, s.log, "保存安装包失败", copyErr)
				return
			}
			if n == 0 || n > maxUpdateArtifactBytes {
				writeErr(w, http.StatusBadRequest, CodeBadInput, "安装包为空或超过 64 MB")
				return
			}
			if err := validateAarch64ELF(tempPath); err != nil {
				writeErr(w, http.StatusBadRequest, CodeBadInput, err.Error())
				return
			}
			size = n
			digest = hex.EncodeToString(hash.Sum(nil))
			continue
		}
		value, readErr := io.ReadAll(io.LimitReader(part, 256<<10))
		part.Close()
		if readErr != nil {
			writeErr(w, http.StatusBadRequest, CodeBadInput, "表单字段不完整")
			return
		}
		switch name {
		case "component", "channel", "version", "notes", "min_host_version", "required", "targets", "upload_id", "sha256":
			fields[name] = strings.TrimSpace(string(value))
		}
	}
	uploadID := fields["upload_id"]
	if uploadID != "" && (s.objects == nil || digest != "") {
		writeErr(w, 400, CodeBadInput, "无效的直传请求")
		return
	}
	if uploadID == "" && (digest == "" || originalName == "" || size == 0) {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "缺少安装包")
		return
	}

	channel := fields["channel"]
	if channel != "test" && channel != "production" {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "channel 需为 test 或 production")
		return
	}
	component := fields["component"]
	if component == "" {
		// 兼容旧上传脚本和旧前端：既有语义缺省是 plugin，新本体必须显式传 body。
		component = "plugin"
	}
	if component != "body" && component != "plugin" {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "component 需为 body 或 plugin")
		return
	}
	version := fields["version"]
	if !validUpdateVersion(version) {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "版本号格式不正确")
		return
	}
	minHost := fields["min_host_version"]
	if minHost == "" {
		minHost = "1.0.0"
	}
	if !validUpdateVersion(minHost) {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "最低宿主版本格式不正确")
		return
	}
	required := fields["required"] == "1" || strings.EqualFold(fields["required"], "true")
	targets, err := parseTargetFingerprints(fields["targets"])
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, err.Error())
		return
	}
	if channel == "test" && len(targets) == 0 {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "测试发布至少指定一个设备码")
		return
	}
	if channel == "production" {
		targets = []string{}
	}
	if s.objects != nil {
		storageName = ros.Objects + storageName
		if uploadID != "" {
			p := s.takeUpload(r, uploadID, app.ID)
			if p == nil {
				writeErr(w, 400, CodeBadInput, "上传已失效，请重新上传")
				return
			}
			defer s.cleanupObject(ros.Staging + uploadID)
			originalName, size, digest = p.filename, p.size, fields["sha256"]
			cloud = true
			err = s.objects.Copy(r.Context(), ros.Staging+uploadID, storageName)
		} else {
			// Older clients send the original multipart request. Only spool it
			// during validation; the permanent artifact still lives in ROS.
			if err = s.checkBucket(r.Context()); err == nil {
				var f *os.File
				f, err = os.Open(tempPath)
				if err == nil {
					cloud = true
					err = s.objects.Put(r.Context(), storageName, f, size, digest)
					f.Close()
				}
			}
		}
		if err != nil {
			internalErr(w, s.log, "保存雨云更新包失败", err)
			return
		}
		actual, err := s.verifyObject(r.Context(), storageName, size)
		if err != nil || (digest != "" && digest != actual) {
			writeErr(w, 400, CodeBadInput, "雨云安装包校验失败，请检查 ARM64 ELF、大小和 SHA-256")
			return
		}
		digest = actual
	} else if err := os.Rename(tempPath, finalPath); err != nil {
		internalErr(w, s.log, "提交安装包文件失败", err)
		return
	}

	now := s.now().Unix()
	admin := adminFrom(r).Admin
	artifact := store.UpdateArtifact{
		AppID: app.ID, Component: component, FileName: originalName,
		StorageName: storageName, SizeBytes: size, SHA256: digest,
		CreatedBy: admin.ID, CreatedAt: now,
	}
	release := store.UpdateRelease{
		AppID: app.ID, Channel: channel, Version: version, Notes: fields["notes"],
		MinHostVersion: minHost, Required: required, Active: true,
		CreatedBy: admin.ID, CreatedAt: now,
	}
	artifactID, releaseID, err := s.st.CreateUpdateRelease(r.Context(), artifact, release, targets)
	if err != nil {
		if errors.Is(err, store.ErrUpdateTargetsRequired) {
			writeErr(w, http.StatusBadRequest, CodeBadInput, "测试发布至少需要一个设备码")
			return
		}
		internalErr(w, s.log, "创建热更新发布失败", err)
		return
	}
	saved = true
	release.ID, release.ArtifactID = releaseID, artifactID
	release.Artifact = artifact
	release.TargetFingerprints = targets
	_ = s.writeAudit(r.Context(), adminFrom(r), "update_release.create",
		fmt.Sprintf("update_release:%d", releaseID), "", jsonOf(map[string]any{
			"component": component, "channel": channel, "version": version, "sha256": digest,
			"size": size, "target_count": len(targets),
		}), clientIP(r))
	writeData(w, updateReleaseJSON(release))
}

func (s *Server) toggleUpdateRelease(w http.ResponseWriter, r *http.Request) {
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
		Active bool `json:"active"`
	}
	if !decode(w, r, &req) {
		return
	}
	hit, err := s.st.SetUpdateReleaseActive(r.Context(), app.ID, id, req.Active)
	if err != nil {
		internalErr(w, s.log, "修改热更新发布状态失败", err)
		return
	}
	if !hit {
		writeErr(w, http.StatusNotFound, CodeBadInput, "热更新发布不存在")
		return
	}
	_ = s.writeAudit(r.Context(), adminFrom(r), "update_release.toggle",
		fmt.Sprintf("update_release:%d", id), "", jsonOf(map[string]any{
			"active": req.Active,
		}), clientIP(r))
	writeData(w, map[string]any{"id": id, "active": req.Active})
}

func (s *Server) promoteUpdateRelease(w http.ResponseWriter, r *http.Request) {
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
	newID, err := s.st.PromoteUpdateRelease(r.Context(), app.ID, id,
		adminFrom(r).Admin.ID, s.now().Unix())
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, CodeBadInput, "热更新发布不存在")
		return
	}
	if err != nil {
		internalErr(w, s.log, "提升为正式发布失败", err)
		return
	}
	_ = s.writeAudit(r.Context(), adminFrom(r), "update_release.promote",
		fmt.Sprintf("update_release:%d", newID), "",
		jsonOf(map[string]any{"source_id": id, "channel": "production"}), clientIP(r))
	writeData(w, map[string]any{"id": newID, "source_id": id, "channel": "production"})
}

func (s *Server) editUpdateRelease(w http.ResponseWriter, r *http.Request) {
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
		Notes          string   `json:"notes"`
		MinHostVersion string   `json:"min_host_version"`
		Required       bool     `json:"required"`
		Active         bool     `json:"active"`
		Targets        []string `json:"target_fingerprints"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Notes = strings.TrimSpace(req.Notes)
	req.MinHostVersion = strings.TrimSpace(req.MinHostVersion)
	if req.MinHostVersion == "" {
		req.MinHostVersion = "1.0.0"
	}
	if !validUpdateVersion(req.MinHostVersion) {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "最低宿主版本格式不正确")
		return
	}
	targets := []string{}
	seen := map[string]bool{}
	for _, target := range req.Targets {
		target = strings.TrimSpace(target)
		if !validDeviceFingerprint(target) {
			writeErr(w, http.StatusBadRequest, CodeBadInput, "目标设备码不合法")
			return
		}
		if !seen[target] {
			seen[target] = true
			targets = append(targets, target)
		}
	}
	hit, err := s.st.UpdateUpdateRelease(r.Context(), app.ID, id, req.Notes,
		req.MinHostVersion, req.Required, req.Active, targets)
	if errors.Is(err, store.ErrUpdateTargetsRequired) {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "测试发布至少需要一个设备码")
		return
	}
	if err != nil {
		internalErr(w, s.log, "编辑热更新发布失败", err)
		return
	}
	if !hit {
		writeErr(w, http.StatusNotFound, CodeBadInput, "热更新发布不存在")
		return
	}
	_ = s.writeAudit(r.Context(), adminFrom(r), "update_release.update",
		fmt.Sprintf("update_release:%d", id), "", jsonOf(map[string]any{
			"notes_changed":    req.Notes != "",
			"min_host_version": req.MinHostVersion,
			"required":         req.Required, "active": req.Active,
			"target_count": len(targets),
		}), clientIP(r))
	writeData(w, map[string]any{"id": id, "updated": true})
}

func (s *Server) listUpdateTargets(w http.ResponseWriter, r *http.Request) {
	app, err := s.appFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "应用不存在")
		return
	}
	targets, err := s.st.ListUpdateTargets(r.Context(), app.ID,
		r.URL.Query().Get("q"), int(queryInt64(r, "limit")))
	if err != nil {
		internalErr(w, s.log, "查询热更新目标设备失败", err)
		return
	}
	out := make([]map[string]any, 0, len(targets))
	for _, target := range targets {
		out = append(out, map[string]any{
			"fingerprint": target.Fingerprint,
			"game_names":  target.GameNames,
			"game_ids":    target.GameIDs,
			"card_ids":    target.CardIDs,
			"models":      target.Models,
			"last_seen":   target.LastSeen,
		})
	}
	writeData(w, out)
}

func (s *Server) deleteUpdateRelease(w http.ResponseWriter, r *http.Request) {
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
	removeArtifact := func(storageName string) error {
		if strings.HasPrefix(storageName, ros.Objects) {
			if s.objects == nil {
				return errors.New("未配置雨云对象存储")
			}
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			return s.objects.Delete(ctx, storageName)
		}
		if storageName == "" || storageName == "." || storageName == ".." || filepath.Base(storageName) != storageName {
			return fmt.Errorf("更新包文件路径非法")
		}
		path := filepath.Join(s.updateDir, storageName)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删除更新包文件: %w", err)
		}
		return nil
	}
	err = s.st.DeleteUpdateRelease(r.Context(), app.ID, id, removeArtifact)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, CodeBadInput, "热更新发布不存在")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, CodeBadInput, "启用中的包仍被其他发布复用，不能删除")
		return
	}
	if err != nil {
		internalErr(w, s.log, "删除热更新发布失败", err)
		return
	}
	_ = s.writeAudit(r.Context(), adminFrom(r), "update_release.delete",
		fmt.Sprintf("update_release:%d", id), "", `{}`, clientIP(r))
	writeData(w, map[string]any{"id": id, "deleted": true})
}
