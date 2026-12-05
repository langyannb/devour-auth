package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/langyannb/devour-auth/internal/httpapi"
)

// 生产模式走纯 HTTP 直连时，cookie 不能用 __Host- 前缀和 Secure，
// 否则浏览器拒收，登录态直接坏掉。这里把登录 + 取当前会话整条链路跑一遍。
func TestProdHTTPLoginCookieIsUsable(t *testing.T) {
	e := setup(t, func(o *httpapi.Options) { o.Env = "prod" })

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &http.Client{Jar: jar}
	body := fmt.Sprintf(`{"username":"admin","password":%q}`, testPass)
	resp, err := c.Post(e.ts.URL+"/admin/api/login", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("登录 = %d", resp.StatusCode)
	}

	var login struct {
		OK   bool `json:"ok"`
		Data struct {
			CSRF string `json:"csrf_token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&login); err != nil {
		t.Fatal(err)
	}
	if !login.OK || login.Data.CSRF == "" {
		t.Fatal("登录响应缺少 csrf_token")
	}

	setCookie := strings.Join(resp.Header.Values("Set-Cookie"), "\n")
	if strings.Contains(setCookie, "Secure") {
		t.Fatalf("HTTP 下不应带 Secure：%s", setCookie)
	}
	if strings.Contains(setCookie, "__Host-") {
		t.Fatalf("HTTP 下不应使用 __Host- 前缀：%s", setCookie)
	}

	req, _ := http.NewRequest(http.MethodGet, e.ts.URL+"/admin/api/me", nil)
	me, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer me.Body.Close()
	if me.StatusCode != http.StatusOK {
		t.Fatalf("带 cookie 取 /admin/api/me = %d（cookie 没被浏览器/客户端接受）", me.StatusCode)
	}
}
