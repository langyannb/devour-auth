package httpapi_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func doBearer(t *testing.T, base, method, path, token, body string) (int, string) {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, base+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("X-Forwarded-For", "8.8.8.8")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func dataOf[T any](t *testing.T, body string) T {
	t.Helper()
	var out struct {
		OK   bool `json:"ok"`
		Data T    `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, body)
	}
	if !out.OK {
		t.Fatalf("响应 ok=false: %s", body)
	}
	return out.Data
}

func TestClientLogUploadAndAdminAccounts(t *testing.T) {
	e := setup(t)
	admin, csrf := e.login(t, "admin", "1.2.3.4")

	if code, body := e.do(t, admin, http.MethodPost, "/admin/api/cards/quick?app_id=1", csrf, "1.2.3.4",
		`{"kind":"day","qty":1,"multiplier":1,"device_limit":1}`); code != http.StatusOK {
		t.Fatalf("发卡失败: %d %s", code, body)
	}
	var kami string
	if err := e.st.DB().QueryRow(`SELECT kami FROM cards ORDER BY id DESC LIMIT 1`).Scan(&kami); err != nil {
		t.Fatal(err)
	}

	loginBody := fmt.Sprintf(
		`{"app":"devour","kami":%q,"device":{"fingerprint":"FP-LOG-1","model":"PHK110","brand":"OnePlus","os":"android","app_version":"1.0.0"},"ts":%d,"nonce":"nonce-log-upload-0001"}`,
		kami, time.Now().Unix())
	code, body := e.do(t, &http.Client{}, http.MethodPost, "/v1/auth/login", "", "8.8.8.8", loginBody)
	if code != http.StatusOK {
		t.Fatalf("客户端登录失败: %d %s", code, body)
	}
	login := dataOf[struct {
		AccessToken string `json:"access_token"`
	}](t, body)
	if login.AccessToken == "" {
		t.Fatalf("没有 access_token: %s", body)
	}
	var cardStatus string
	if err := e.st.DB().QueryRow(`SELECT status FROM cards ORDER BY id DESC LIMIT 1`).Scan(&cardStatus); err != nil {
		t.Fatal(err)
	}
	if cardStatus != "active" {
		t.Fatalf("卡密首次登录后状态应为 active，得到 %s", cardStatus)
	}

	// 未带令牌被拒绝
	if code, _ := doBearer(t, e.ts.URL, http.MethodPost, "/v1/logs", "", `{"session":"s1","seq":0,"text":"x"}`); code != http.StatusUnauthorized {
		t.Fatalf("无令牌应 401，得到 %d", code)
	}

	upload := func(seq int, text string) (int, string) {
		payload := fmt.Sprintf(
			`{"session":"abc123def4567890","seq":%d,"text":%q,"app_version":"1.0.0","player":{"name":"球球测试员","id":"QQ998877"}}`,
			seq, text)
		return doBearer(t, e.ts.URL, http.MethodPost, "/v1/logs", login.AccessToken, payload)
	}
	if code, body := upload(0, "line one\n"); code != http.StatusOK {
		t.Fatalf("上报 seq0 失败: %d %s", code, body)
	}
	// 同 seq 重传：幂等覆盖，不重复
	if code, body := upload(0, "line one\n"); code != http.StatusOK {
		t.Fatalf("重传 seq0 失败: %d %s", code, body)
	}
	if code, body := upload(1, "line two\n"); code != http.StatusOK {
		t.Fatalf("上报 seq1 失败: %d %s", code, body)
	}

	// 非法 session / 超大文本 → 400
	if code, _ := doBearer(t, e.ts.URL, http.MethodPost, "/v1/logs", login.AccessToken,
		`{"session":"bad session!","seq":0,"text":"x"}`); code != http.StatusBadRequest {
		t.Fatalf("非法 session 应 400，得到 %d", code)
	}

	// 管理端账号列表
	code, body = e.do(t, admin, http.MethodGet, "/admin/api/users?app_id=1&q=QQ998877", "", "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("账号列表失败: %d %s", code, body)
	}
	list := dataOf[struct {
		Items []map[string]any `json:"items"`
		Total int64            `json:"total"`
	}](t, body)
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("账号列表条数不对: %s", body)
	}
	item := list.Items[0]
	if item["game_name"] != "球球测试员" || item["game_id"] != "QQ998877" ||
		item["kami"] != kami || item["fingerprint"] != "FP-LOG-1" {
		t.Fatalf("账号字段不对: %v", item)
	}
	if item["log_sessions"] != float64(1) || item["log_bytes"] != float64(18) {
		t.Fatalf("日志摘要不对: %v", item)
	}
	deviceID := int64(item["device_id"].(float64))

	// 日志会话列表
	code, body = e.do(t, admin, http.MethodGet, fmt.Sprintf("/admin/api/users/%d/logs", deviceID), "", "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("日志会话列表失败: %d %s", code, body)
	}
	sessions := dataOf[struct {
		Items []struct {
			Session string `json:"session"`
			Chunks  int64  `json:"chunks"`
		} `json:"items"`
	}](t, body)
	if len(sessions.Items) != 1 || sessions.Items[0].Session != "abc123def4567890" || sessions.Items[0].Chunks != 2 {
		t.Fatalf("日志会话不对: %s", body)
	}

	// 日志全文
	code, body = e.do(t, admin, http.MethodGet,
		fmt.Sprintf("/admin/api/users/%d/logs/abc123def4567890", deviceID), "", "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("读日志失败: %d %s", code, body)
	}
	content := dataOf[struct {
		Content string `json:"content"`
	}](t, body)
	if content.Content != "line one\nline two\n" {
		t.Fatalf("日志内容不对: %q", content.Content)
	}

	// 其它应用看不到
	code, body = e.do(t, admin, http.MethodGet, "/admin/api/users?app_id=999", "", "1.2.3.4", "")
	if code != http.StatusOK || dataOf[struct {
		Total int64 `json:"total"`
	}](t, body).Total != 0 {
		t.Fatalf("跨应用应查不到: %d %s", code, body)
	}
}

func TestClientCrashLogUpload(t *testing.T) {
	e := setup(t)
	admin, csrf := e.login(t, "admin", "1.2.3.4")
	if code, body := e.do(t, admin, http.MethodPost, "/admin/api/cards/quick?app_id=1", csrf, "1.2.3.4",
		`{"kind":"day","qty":1,"multiplier":1,"device_limit":1}`); code != http.StatusOK {
		t.Fatalf("发卡失败: %d %s", code, body)
	}
	var kami string
	if err := e.st.DB().QueryRow(`SELECT kami FROM cards ORDER BY id DESC LIMIT 1`).Scan(&kami); err != nil {
		t.Fatal(err)
	}
	loginBody := fmt.Sprintf(
		`{"app":"devour","kami":%q,"device":{"fingerprint":"FP-CRASH-1","model":"PHK110","brand":"OnePlus","os":"android","app_version":"1.0.0"},"ts":%d,"nonce":"nonce-crash-upload-01"}`,
		kami, time.Now().Unix())
	code, body := e.do(t, &http.Client{}, http.MethodPost, "/v1/auth/login", "", "8.8.8.8", loginBody)
	if code != http.StatusOK {
		t.Fatalf("客户端登录失败: %d %s", code, body)
	}
	token := dataOf[struct {
		AccessToken string `json:"access_token"`
	}](t, body).AccessToken

	// 崩溃报告（kind=crash）：文件名去掉 .log 当 session
	payload := `{"session":"crash-1797775138","kind":"crash","seq":0,"text":"== Devour native crash report ==\n","app_version":"1.0.0","player":{"name":"崩溃测试","id":"QQ1"}}`
	if code, body := doBearer(t, e.ts.URL, http.MethodPost, "/v1/logs", token, payload); code != http.StatusOK {
		t.Fatalf("上报崩溃日志失败: %d %s", code, body)
	}
	// 非法 kind
	if code, _ := doBearer(t, e.ts.URL, http.MethodPost, "/v1/logs", token,
		`{"session":"crash-1","kind":"bogus","seq":0,"text":"x"}`); code != http.StatusBadRequest {
		t.Fatalf("非法 kind 应 400，得到 %d", code)
	}

	code, body = e.do(t, admin, http.MethodGet, "/admin/api/users?app_id=1&q=FP-CRASH-1", "", "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("账号列表失败: %d %s", code, body)
	}
	list := dataOf[struct {
		Items []map[string]any `json:"items"`
	}](t, body)
	if len(list.Items) != 1 {
		t.Fatalf("账号列表条数不对: %s", body)
	}
	item := list.Items[0]
	if item["crash_sessions"] != float64(1) || item["log_sessions"] != float64(1) {
		t.Fatalf("崩溃会话计数不对: %v", item)
	}
	deviceID := int64(item["device_id"].(float64))

	code, body = e.do(t, admin, http.MethodGet, fmt.Sprintf("/admin/api/users/%d/logs", deviceID), "", "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("日志会话列表失败: %d %s", code, body)
	}
	sessions := dataOf[struct {
		Items []struct {
			Session string `json:"session"`
			Kind    string `json:"kind"`
		} `json:"items"`
	}](t, body)
	if len(sessions.Items) != 1 || sessions.Items[0].Session != "crash-1797775138" || sessions.Items[0].Kind != "crash" {
		t.Fatalf("崩溃会话标记不对: %s", body)
	}
	code, body = e.do(t, admin, http.MethodGet,
		fmt.Sprintf("/admin/api/users/%d/logs/crash-1797775138", deviceID), "", "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("读崩溃日志失败: %d %s", code, body)
	}
	if got := dataOf[struct {
		Content string `json:"content"`
	}](t, body).Content; got != "== Devour native crash report ==\n" {
		t.Fatalf("崩溃日志内容不对: %q", got)
	}
}
