package httpapi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

func minimalArm64ELF() []byte {
	data := make([]byte, 64)
	copy(data, []byte{0x7f, 'E', 'L', 'F', 2, 1})
	data[18], data[19] = 0xb7, 0
	return data
}

func uploadUpdate(t *testing.T, e env, client *http.Client, csrf, channel, version, targets string, data []byte) (int, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for key, value := range map[string]string{
		"channel": channel, "version": version, "notes": "test release",
		"min_host_version": "1.0.0", "required": "0", "targets": targets,
	} {
		if err := w.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := w.CreateFormFile("artifact", "plugin.so")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost,
		e.ts.URL+"/admin/api/update-releases?app_id=1", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(reply)
}

func clientLoginToken(t *testing.T, e env, kami, fingerprint, nonce string) string {
	t.Helper()
	body := fmt.Sprintf(
		`{"app":"devour","kami":%q,"device":{"fingerprint":%q,"model":"PHK110","brand":"OnePlus","os":"android","app_version":"1.0.0"},"ts":%d,"nonce":%q}`,
		kami, fingerprint, time.Now().Unix(), nonce)
	code, reply := e.do(t, &http.Client{}, http.MethodPost, "/v1/auth/login", "", "8.8.8.8", body)
	if code != http.StatusOK {
		t.Fatalf("客户端登录失败: %d %s", code, reply)
	}
	return dataOf[struct {
		AccessToken string `json:"access_token"`
	}](t, reply).AccessToken
}

func TestHotUpdateTestTargetAndDownloadAccess(t *testing.T) {
	e := setup(t)
	admin, csrf := e.login(t, "admin", "1.2.3.4")
	if code, body := e.do(t, admin, http.MethodPost, "/admin/api/cards/quick?app_id=1", csrf, "1.2.3.4",
		`{"kind":"day","qty":1,"multiplier":1,"device_limit":1}`); code != http.StatusOK {
		t.Fatalf("发卡失败: %d %s", code, body)
	}
	var kami string
	var cardID int64
	if err := e.st.DB().QueryRow(`SELECT id, kami FROM cards ORDER BY id DESC LIMIT 1`).Scan(&cardID, &kami); err != nil {
		t.Fatal(err)
	}
	code, body := e.do(t, admin, http.MethodPost, "/admin/api/client-accounts?app_id=1", csrf, "1.2.3.4",
		`{"label":"测试客户","note":"自动化测试"}`)
	if code != http.StatusOK {
		t.Fatalf("创建客户档案失败: %d %s", code, body)
	}
	targetID := dataOf[struct {
		ID int64 `json:"id"`
	}](t, body).ID
	code, body = e.do(t, admin, http.MethodPost,
		fmt.Sprintf("/admin/api/cards/%d/client-account?app_id=1", cardID), csrf, "1.2.3.4",
		fmt.Sprintf(`{"account_id":%d}`, targetID))
	if code != http.StatusOK {
		t.Fatalf("卡密关联档案失败: %d %s", code, body)
	}

	elf := minimalArm64ELF()
	code, body = uploadUpdate(t, e, admin, csrf, "test", "1.1.0", fmt.Sprint(targetID), elf)
	if code != http.StatusOK {
		t.Fatalf("上传测试包失败: %d %s", code, body)
	}
	testReleaseID := dataOf[struct {
		ID int64 `json:"id"`
	}](t, body).ID
	code, body = uploadUpdate(t, e, admin, csrf, "production", "1.0.1", "", elf)
	if code != http.StatusOK {
		t.Fatalf("上传正式包失败: %d %s", code, body)
	}

	token := clientLoginToken(t, e, kami, "FP-HOT-1", "nonce-hot-update-0001")
	code, body = doBearer(t, e.ts.URL, http.MethodGet,
		"/v1/updates/resolve?host_version=1.0.0", token, "")
	if code != http.StatusOK {
		t.Fatalf("解析测试更新失败: %d %s", code, body)
	}
	resolved := dataOf[struct {
		Release struct {
			ID      int64  `json:"id"`
			Channel string `json:"channel"`
			Version string `json:"version"`
			SHA256  string `json:"sha256"`
		} `json:"release"`
	}](t, body).Release
	if resolved.ID != testReleaseID || resolved.Channel != "test" || resolved.Version != "1.1.0" {
		t.Fatalf("应优先下发测试包: %+v", resolved)
	}
	sum := sha256.Sum256(elf)
	if resolved.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("摘要不一致: %s", resolved.SHA256)
	}

	code, download := doBearer(t, e.ts.URL, http.MethodGet,
		fmt.Sprintf("/v1/updates/%d/artifact", testReleaseID), token, "")
	if code != http.StatusOK || len(download) != len(elf) {
		t.Fatalf("下载测试包失败: %d %d bytes", code, len(download))
	}

	// 把卡迁到另一个档案后，测试资格留在原客户档案，不能随卡密漂走。
	code, body = e.do(t, admin, http.MethodPost, "/admin/api/client-accounts?app_id=1", csrf, "1.2.3.4",
		`{"label":"正式客户","note":""}`)
	if code != http.StatusOK {
		t.Fatalf("创建第二个档案失败: %d %s", code, body)
	}
	otherID := dataOf[struct {
		ID int64 `json:"id"`
	}](t, body).ID
	code, body = e.do(t, admin, http.MethodPost,
		fmt.Sprintf("/admin/api/cards/%d/client-account?app_id=1", cardID), csrf, "1.2.3.4",
		fmt.Sprintf(`{"account_id":%d}`, otherID))
	if code != http.StatusOK {
		t.Fatalf("迁移卡密档案失败: %d %s", code, body)
	}
	code, body = doBearer(t, e.ts.URL, http.MethodGet,
		"/v1/updates/resolve?host_version=1.0.0", token, "")
	if code != http.StatusOK {
		t.Fatalf("重新解析更新失败: %d %s", code, body)
	}
	fallback := dataOf[struct {
		Release struct {
			Channel string `json:"channel"`
			Version string `json:"version"`
		} `json:"release"`
	}](t, body).Release
	if fallback.Channel != "production" || fallback.Version != "1.0.1" {
		t.Fatalf("换档案后应落到正式包: %+v", fallback)
	}
	code, _ = doBearer(t, e.ts.URL, http.MethodGet,
		fmt.Sprintf("/v1/updates/%d/artifact", testReleaseID), token, "")
	if code != http.StatusNotFound {
		t.Fatalf("无测试资格下载应 404，得到 %d", code)
	}

	// 提升会生成独立 production 记录并复用 artifact。
	code, body = e.do(t, admin, http.MethodPost,
		fmt.Sprintf("/admin/api/update-releases/%d/promote?app_id=1", testReleaseID), csrf, "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("提升正式失败: %d %s", code, body)
	}
	var releases int
	if err := e.st.DB().QueryRow(
		`SELECT COUNT(*) FROM update_releases WHERE channel='production'`).Scan(&releases); err != nil {
		t.Fatal(err)
	}
	if releases != 2 {
		t.Fatalf("正式发布记录应为 2，得到 %d", releases)
	}
}

func TestHotUpdateRejectsInvalidArtifact(t *testing.T) {
	e := setup(t)
	admin, csrf := e.login(t, "admin", "1.2.3.4")
	code, body := uploadUpdate(t, e, admin, csrf, "production", "1.0.0", "", []byte("not elf"))
	if code != http.StatusBadRequest || !strings.Contains(body, "安装包") {
		t.Fatalf("无效 ELF 应被拒绝: %d %s", code, body)
	}
}
