package httpapi

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/langyannb/devour-auth/internal/store"
)

const (
	maxUpdateArtifactBytes = 64 << 20
	maxMultipartOverhead   = 1 << 20
)

func updateReleaseJSON(r store.UpdateRelease) map[string]any {
	targets := r.TargetIDs
	if targets == nil {
		targets = []int64{}
	}
	return map[string]any{
		"id": r.ID, "app_id": r.AppID, "artifact_id": r.ArtifactID,
		"channel": r.Channel, "version": r.Version, "notes": r.Notes,
		"min_host_version": r.MinHostVersion, "required": r.Required,
		"active": r.Active, "target_ids": targets,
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

func parseTargetIDs(raw string) ([]int64, error) {
	seen := map[int64]bool{}
	var out []int64
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		id, err := strconv.ParseInt(item, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("目标客户档案不合法")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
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
	defer func() {
		if !saved {
			_ = os.Remove(tempPath)
			_ = os.Remove(finalPath)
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
		case "channel", "version", "notes", "min_host_version", "required", "targets":
			fields[name] = strings.TrimSpace(string(value))
		}
	}
	if digest == "" || originalName == "" || size == 0 {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "缺少安装包")
		return
	}

	channel := fields["channel"]
	if channel != "test" && channel != "production" {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "channel 需为 test 或 production")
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
	targets, err := parseTargetIDs(fields["targets"])
	if err != nil {
		writeErr(w, http.StatusBadRequest, CodeBadInput, err.Error())
		return
	}
	if channel == "test" && len(targets) == 0 {
		writeErr(w, http.StatusBadRequest, CodeBadInput, "测试发布至少指定一个客户档案")
		return
	}
	if channel == "production" {
		targets = nil
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		internalErr(w, s.log, "提交安装包文件失败", err)
		return
	}

	now := s.now().Unix()
	admin := adminFrom(r).Admin
	artifact := store.UpdateArtifact{
		AppID: app.ID, Component: "plugin", FileName: originalName,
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
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, CodeBadInput, "测试目标客户档案不存在或不属于当前应用")
			return
		}
		internalErr(w, s.log, "创建热更新发布失败", err)
		return
	}
	saved = true
	release.ID, release.ArtifactID = releaseID, artifactID
	release.Artifact = artifact
	release.TargetIDs = targets
	_ = s.writeAudit(r.Context(), adminFrom(r), "update_release.create",
		fmt.Sprintf("update_release:%d", releaseID), "", jsonOf(map[string]any{
			"channel": channel, "version": version, "sha256": digest,
			"size": size, "targets": targets,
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
