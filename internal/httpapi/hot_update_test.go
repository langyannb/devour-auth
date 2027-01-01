package httpapi_test

import (
	"bytes"
	"context"
	"errors"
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
	return uploadUpdateComponent(t, e, client, csrf, "plugin", channel, version, targets, data)
}

func uploadUpdateComponent(t *testing.T, e env, client *http.Client, csrf, component, channel, version, targets string, data []byte) (int, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for key, value := range map[string]string{
		"component": component, "channel": channel, "version": version, "notes": "test release",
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

func quickCard(t *testing.T, e env, admin *http.Client, csrf string) string {
	t.Helper()
	if code, body := e.do(t, admin, http.MethodPost, "/admin/api/cards/quick?app_id=1", csrf, "1.2.3.4",
		`{"kind":"day","qty":1,"multiplier":1,"device_limit":1}`); code != http.StatusOK {
		t.Fatalf("发卡失败: %d %s", code, body)
	}
	var kami string
	if err := e.st.DB().QueryRow(`SELECT kami FROM cards ORDER BY id DESC LIMIT 1`).Scan(&kami); err != nil {
		t.Fatal(err)
	}
	return kami
}

func resolvedRelease(t *testing.T, e env, token string) (int64, string, string) {
	t.Helper()
	code, body := doBearer(t, e.ts.URL, http.MethodGet,
		"/v1/updates/resolve?host_version=1.0.0", token, "")
	if code != http.StatusOK {
		t.Fatalf("解析更新失败: %d %s", code, body)
	}
	release := dataOf[struct {
		Release *struct {
			ID      int64  `json:"id"`
			Channel string `json:"channel"`
			Version string `json:"version"`
		} `json:"release"`
	}](t, body).Release
	if release == nil {
		return 0, "", ""
	}
	return release.ID, release.Channel, release.Version
}

func TestHotUpdateDeviceTargetEditingAndDownloadAccess(t *testing.T) {
	e := setup(t)
	admin, csrf := e.login(t, "admin", "1.2.3.4")
	kamiA := quickCard(t, e, admin, csrf)
	tokenHot := clientLoginToken(t, e, kamiA, "FP-HOT-DEVICE-1", "nonce-hot-update-0001")
	elf := minimalArm64ELF()

	code, body := uploadUpdate(t, e, admin, csrf, "test", "1.1.0", "FP-HOT-DEVICE-1", elf)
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
	prodReleaseID := dataOf[struct {
		ID int64 `json:"id"`
	}](t, body).ID

	if id, channel, version := resolvedRelease(t, e, tokenHot); id != testReleaseID ||
		channel != "test" || version != "1.1.0" {
		t.Fatalf("目标设备应优先收到测试包: id=%d channel=%s version=%s", id, channel, version)
	}
	code, body = doBearer(t, e.ts.URL, http.MethodGet,
		fmt.Sprintf("/v1/updates/%d/artifact", testReleaseID), tokenHot, "")
	if code != http.StatusOK || len(body) != len(elf) {
		t.Fatalf("下载测试包失败: %d %d bytes", code, len(body))
	}
	if !bytes.Equal([]byte(body), elf) {
		t.Fatalf("下载内容异常")
	}

	// 同一设备换卡、换球球号后仍命中测试；换设备则落到正式。
	kamiB := quickCard(t, e, admin, csrf)
	tokenSameDevice := clientLoginToken(t, e, kamiB, "FP-HOT-DEVICE-1", "nonce-hot-update-0002")
	if _, channel, _ := resolvedRelease(t, e, tokenSameDevice); channel != "test" {
		t.Fatalf("同一设备换卡后应继续命中测试，得到 %s", channel)
	}
	kamiC := quickCard(t, e, admin, csrf)
	tokenOther := clientLoginToken(t, e, kamiC, "FP-OTHER-DEVICE-9", "nonce-hot-update-0003")
	if _, channel, version := resolvedRelease(t, e, tokenOther); channel != "production" || version != "1.0.1" {
		t.Fatalf("非目标设备应收到正式包: %s %s", channel, version)
	}
	code, _ = doBearer(t, e.ts.URL, http.MethodGet,
		fmt.Sprintf("/v1/updates/%d/artifact", testReleaseID), tokenOther, "")
	if code != http.StatusNotFound {
		t.Fatalf("非目标设备下载测试包应 404，得到 %d", code)
	}

	// 上传玩家资料后，目标候选列表可按球球用户名搜索并同时返回设备码。
	logBody := `{"session":"hot-update-session","seq":0,"text":"","app_version":"1.0.0","player":{"name":"热更新测试员","id":"QQ-HOT-1"}}`
	if code, body := doBearer(t, e.ts.URL, http.MethodPost, "/v1/logs", tokenHot, logBody); code != http.StatusOK {
		t.Fatalf("上报玩家资料失败: %d %s", code, body)
	}
	code, body = e.do(t, admin, http.MethodGet,
		"/admin/api/update-targets?app_id=1&q=热更新测试员", "", "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("查询目标设备失败: %d %s", code, body)
	}
	targets := dataOf[[]map[string]any](t, body)
	if len(targets) != 1 || targets[0]["fingerprint"] != "FP-HOT-DEVICE-1" {
		t.Fatalf("目标候选应按球球用户名找到设备码: %s", body)
	}

	// 发布后修改测试目标：旧设备降回正式，新设备自动命中测试。
	code, body = e.do(t, admin, http.MethodPut,
		fmt.Sprintf("/admin/api/update-releases/%d?app_id=1", testReleaseID), csrf, "1.2.3.4",
		`{"notes":"改给另一台设备","min_host_version":"1.0.0","required":false,"active":true,"target_fingerprints":["FP-OTHER-DEVICE-9"]}`)
	if code != http.StatusOK {
		t.Fatalf("编辑测试目标失败: %d %s", code, body)
	}
	if _, channel, _ := resolvedRelease(t, e, tokenHot); channel != "production" {
		t.Fatalf("移出目标后旧设备应回到正式，得到 %s", channel)
	}
	if id, channel, _ := resolvedRelease(t, e, tokenOther); id != testReleaseID || channel != "test" {
		t.Fatalf("加入目标后新设备应命中测试: id=%d channel=%s", id, channel)
	}

	// 提升会生成独立 production 记录并复用 artifact。
	code, body = e.do(t, admin, http.MethodPost,
		fmt.Sprintf("/admin/api/update-releases/%d/promote?app_id=1", testReleaseID), csrf, "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("提升正式失败: %d %s", code, body)
	}
	promotedReleaseID := dataOf[struct {
		ID int64 `json:"id"`
	}](t, body).ID
	var releases int
	if err := e.st.DB().QueryRow(
		`SELECT COUNT(*) FROM update_releases WHERE channel='production'`).Scan(&releases); err != nil {
		t.Fatal(err)
	}
	if releases != 2 {
		t.Fatalf("正式发布记录应为 2，得到 %d", releases)
	}

	// 停用且未共享的包可永久删除；测试包已被正式记录复用，不能删。
	code, body = e.do(t, admin, http.MethodPost,
		fmt.Sprintf("/admin/api/update-releases/%d/toggle?app_id=1", prodReleaseID), csrf, "1.2.3.4",
		`{"active":false}`)
	if code != http.StatusOK {
		t.Fatalf("停用待删包失败: %d %s", code, body)
	}
	if err := e.st.DeleteUpdateRelease(context.Background(), 1, prodReleaseID,
		func(string) error { return errors.New("disk full") }); err == nil {
		t.Fatal("文件删除失败时数据库删除应回滚")
	}
	var stillThere int
	if err := e.st.DB().QueryRow(
		`SELECT COUNT(*) FROM update_releases WHERE id=?`, prodReleaseID).
		Scan(&stillThere); err != nil {
		t.Fatal(err)
	}
	if stillThere != 1 {
		t.Fatalf("文件删除失败后发布记录不应消失，剩余 %d", stillThere)
	}
	code, body = e.do(t, admin, http.MethodDelete,
		fmt.Sprintf("/admin/api/update-releases/%d?app_id=1", prodReleaseID), csrf, "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("删除无用包失败: %d %s", code, body)
	}
	code, _ = e.do(t, admin, http.MethodDelete,
		fmt.Sprintf("/admin/api/update-releases/%d?app_id=1", testReleaseID), csrf, "1.2.3.4", "")
	if code != http.StatusConflict {
		t.Fatalf("共享测试包应禁止删除，得到 %d", code)
	}
	// 两条共享记录都停用后，先删一条只删记录；删最后一条时才清理共享文件。
	code, body = e.do(t, admin, http.MethodPost,
		fmt.Sprintf("/admin/api/update-releases/%d/toggle?app_id=1", testReleaseID), csrf, "1.2.3.4",
		`{"active":false}`)
	if code != http.StatusOK {
		t.Fatalf("停用共享测试包失败: %d %s", code, body)
	}
	code, body = e.do(t, admin, http.MethodPost,
		fmt.Sprintf("/admin/api/update-releases/%d/toggle?app_id=1", promotedReleaseID), csrf, "1.2.3.4",
		`{"active":false}`)
	if code != http.StatusOK {
		t.Fatalf("停用共享正式包失败: %d %s", code, body)
	}
	code, body = e.do(t, admin, http.MethodDelete,
		fmt.Sprintf("/admin/api/update-releases/%d?app_id=1", testReleaseID), csrf, "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("第一条共享停用记录应可删除: %d %s", code, body)
	}
	code, body = e.do(t, admin, http.MethodDelete,
		fmt.Sprintf("/admin/api/update-releases/%d?app_id=1", promotedReleaseID), csrf, "1.2.3.4", "")
	if code != http.StatusOK {
		t.Fatalf("最后一条共享停用记录应可删除: %d %s", code, body)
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

func TestHotUpdateTargetsSurviveDeviceMigrationAndPreregistration(t *testing.T) {
	e := setup(t)
	admin, csrf := e.login(t, "admin", "1.2.3.4")
	kami := quickCard(t, e, admin, csrf)
	const historical = "FP-HOT-HISTORY-1"
	const migrated = "FP-HOT-STABLE-2"
	const future = "FP-HOT-FUTURE-3"
	token := clientLoginToken(t, e, kami, historical, "nonce-target-history-01")
	path := "/admin/api/update-releases"

	// 设备码资格不依赖当前卡密或设备记录：可提前发给尚未注册的稳定码。
	code, body := uploadUpdate(t, e, admin, csrf, "test", "1.1.0",
		historical+","+future, minimalArm64ELF())
	if code != http.StatusOK {
		t.Fatalf("未知稳定设备码应可预设: %d %s", code, body)
	}
	id := dataOf[struct {
		ID int64 `json:"id"`
	}](t, body).ID

	// 迁移会改写原设备记录的指纹；旧码仍保留在名单，需要能重新保存并且
	// 新码立即命中同一个测试包。
	if _, err := e.st.DB().Exec(
		`UPDATE devices SET fingerprint=? WHERE fingerprint=?`, migrated, historical); err != nil {
		t.Fatal(err)
	}
	code, body = e.do(t, admin, http.MethodPut, fmt.Sprintf("%s/%d?app_id=1", path, id),
		csrf, "1.2.3.4", fmt.Sprintf(
			`{"notes":"迁移后保留双码","min_host_version":"1.0.0","required":false,"active":true,"target_fingerprints":[%q,%q,%q]}`,
			historical, migrated, future))
	if code != http.StatusOK {
		t.Fatalf("保存含历史设备码的名单失败: %d %s", code, body)
	}
	var count int
	if err := e.st.DB().QueryRow(
		`SELECT COUNT(*) FROM update_release_devices WHERE release_id=?`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("迁移后应保留三个目标，实际 %d", count)
	}
	if got, channel, _ := resolvedRelease(t, e, token); got != id || channel != "test" {
		t.Fatalf("迁移后的稳定码应命中测试包: id=%d channel=%s", got, channel)
	}

	code, body = e.do(t, admin, http.MethodPut, fmt.Sprintf("%s/%d?app_id=1", path, id),
		csrf, "1.2.3.4",
		`{"notes":"","min_host_version":"1.0.0","required":false,"active":true,"target_fingerprints":[]}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "至少需要一个设备码") {
		t.Fatalf("空测试名单应明确拒绝: %d %s", code, body)
	}
	code, body = e.do(t, admin, http.MethodPut, path+"/999999?app_id=1", csrf, "1.2.3.4",
		`{"notes":"","min_host_version":"1.0.0","required":false,"active":true,"target_fingerprints":["FP-HOT-HISTORY-1"]}`)
	if code != http.StatusNotFound || !strings.Contains(body, "发布不存在") {
		t.Fatalf("不存在的发布应返回 404: %d %s", code, body)
	}
}

func TestLegacyUploadDefaultsToPlugin(t *testing.T) {
	e := setup(t)
	admin, csrf := e.login(t, "admin", "1.2.3.4")
	code, body := uploadUpdateComponent(t, e, admin, csrf, "", "production", "1.0.0", "",
		minimalArm64ELF())
	if code != http.StatusOK {
		t.Fatalf("旧上传请求应成功: %d %s", code, body)
	}
	if component := dataOf[struct {
		Component string `json:"component"`
	}](t, body).Component; component != "plugin" {
		t.Fatalf("缺省 component 应为 plugin，得到 %q", component)
	}
}

func TestBodyUpdateByDeviceHeader(t *testing.T) {
	e := setup(t)
	admin, csrf := e.login(t, "admin", "1.2.3.4")
	kami := quickCard(t, e, admin, csrf)
	_ = clientLoginToken(t, e, kami, "FP-BODY-DEVICE-1", "nonce-body-update-0001")
	elf := minimalArm64ELF()
	code, body := uploadUpdateComponent(t, e, admin, csrf, "body", "test", "3.0.0",
		"FP-BODY-DEVICE-1", elf)
	if code != http.StatusOK {
		t.Fatalf("上传本体测试包失败: %d %s", code, body)
	}
	releaseID := dataOf[struct {
		ID int64 `json:"id"`
	}](t, body).ID

	request := func(path, device string) (int, string) {
		req, err := http.NewRequest(http.MethodGet, e.ts.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Devour-Device", device)
		req.Header.Set("X-Forwarded-For", "8.8.8.8")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}
	code, body = request("/v1/body/resolve?app=devour", "FP-BODY-DEVICE-1")
	if code != http.StatusOK {
		t.Fatalf("解析本体更新失败: %d %s", code, body)
	}
	gotID := dataOf[struct {
		Release struct {
			ID int64 `json:"id"`
		} `json:"release"`
	}](t, body).Release.ID
	if gotID != releaseID {
		t.Fatalf("本体更新 id=%d want %d", gotID, releaseID)
	}
	code, body = request(fmt.Sprintf("/v1/body/%d/artifact?app=devour", releaseID), "FP-BODY-DEVICE-1")
	if code != http.StatusOK || !bytes.Equal([]byte(body), elf) {
		t.Fatalf("下载本体测试包失败: %d", code)
	}
	code, _ = request(fmt.Sprintf("/v1/body/%d/artifact?app=devour", releaseID), "FP-OTHER-DEVICE")
	if code != http.StatusNotFound {
		t.Fatalf("非目标设备下载本体应 404，得到 %d", code)
	}
}
