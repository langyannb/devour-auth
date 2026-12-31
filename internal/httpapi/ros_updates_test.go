package httpapi_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/langyannb/devour-auth/internal/config"
	"github.com/langyannb/devour-auth/internal/httpapi"
	"github.com/langyannb/devour-auth/internal/ros"
)

// Opt-in: only the object store is real. Accounts and releases use a temporary DB.
func TestROSIntegration(t *testing.T) {
	if os.Getenv("DEVOUR_ROS_TEST") != "1" {
		t.Skip("set DEVOUR_ROS_TEST=1 with a dedicated bucket")
	}
	client, err := ros.New(config.Load().ROS)
	if err != nil || client == nil {
		t.Fatal("missing ROS config")
	}
	for _, prefix := range []string{ros.Staging, ros.Objects} {
		if err := client.CheckPrivate(t.Context(), prefix); err != nil {
			t.Fatal(err)
		}
	}
	e := setup(t, func(o *httpapi.Options) { o.Objects = client })
	admin, csrf := e.login(t, "admin", "1.2.3.4")
	const device = "FP-TEST-ROS"
	clientLoginToken(t, e, quickCard(t, e, admin, csrf), device, "nonce-ros-test-0001")
	const path = "/admin/api/update-releases"
	code, reply := e.do(t, admin, "POST", path+"/prepare?app_id=1", csrf, "1.2.3.4", `{"name":"demo.so","size":64}`)
	var ticket struct {
		Data struct {
			URL string `json:"url"`
			ID  string `json:"upload_id"`
		}
	}
	if code != 200 || json.Unmarshal([]byte(reply), &ticket) != nil || ticket.Data.ID == "" {
		t.Fatalf("prepare: %d", code)
	}
	defer client.Delete(context.Background(), ros.Staging+ticket.Data.ID)
	elf := minimalArm64ELF()
	req, err := http.NewRequest("PUT", ticket.Data.URL, bytes.NewReader(elf))
	if err != nil {
		t.Fatal("invalid URL")
	}
	direct := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	if origin := os.Getenv("DEVOUR_ROS_TEST_ORIGIN"); origin != "" {
		preflight := req.Clone(t.Context())
		preflight.Method, preflight.Body, preflight.ContentLength = "OPTIONS", nil, 0
		preflight.Header.Set("Origin", origin)
		preflight.Header.Set("Access-Control-Request-Method", "PUT")
		preflight.Header.Set("Access-Control-Request-Headers", "content-type")
		res, err := direct.Do(preflight)
		if err != nil {
			t.Fatal("CORS preflight failed")
		}
		res.Body.Close()
		allowed := res.Header.Get("Access-Control-Allow-Origin")
		methods := res.Header.Get("Access-Control-Allow-Methods")
		if res.StatusCode/100 != 2 || (allowed != "*" && allowed != origin) ||
			(methods != "*" && !strings.Contains(methods, "PUT")) {
			t.Fatal("CORS blocked")
		}
		req.Header.Set("Origin", origin)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := direct.Do(req)
	if err != nil {
		t.Fatal("PUT failed")
	}
	resp.Body.Close()
	if origin := req.Header.Get("Origin"); origin != "" {
		if allow := resp.Header.Get("Access-Control-Allow-Origin"); allow != "*" && allow != origin {
			t.Fatal("PUT missing CORS")
		}
	}
	if resp.StatusCode/100 != 2 {
		t.Fatalf("PUT: %d", resp.StatusCode)
	}
	finish := func() (int, string) {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		for k, v := range map[string]string{"component": "body", "version": "test-ros", "channel": "test",
			"targets": device, "upload_id": ticket.Data.ID, "sha256": fmt.Sprintf("%x", sha256.Sum256(elf))} {
			m.WriteField(k, v)
		}
		m.Close()
		r, _ := http.NewRequest("POST", e.ts.URL+path+"?app_id=1", &b)
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("X-Forwarded-For", "1.2.3.4")
		r.Header.Set("Content-Type", m.FormDataContentType())
		res, err := admin.Do(r)
		if err != nil {
			t.Fatal("finish failed")
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(data)
	}
	code, reply = finish()
	if code != 200 {
		t.Fatalf("finish: %d %s", code, reply)
	}
	release, err := e.st.ResolveUpdateRelease(t.Context(), 1, device, "body")
	if err != nil || !strings.HasPrefix(release.Artifact.StorageName, ros.Objects) {
		t.Fatal("object missing")
	}
	defer client.Delete(context.Background(), release.Artifact.StorageName)
	if code, _ := finish(); code != 400 {
		t.Fatal("upload reused")
	}
	for _, tc := range []struct {
		fp, rangeHeader string
		status          int
		want            []byte
	}{{device, "", 200, elf}, {"FP-OTHER-ROS", "", 404, nil}, {device, "bytes=0-3", 206, elf[:4]}} {
		r, _ := http.NewRequest("GET", fmt.Sprintf("%s/v1/body/%d/artifact?app=devour", e.ts.URL, release.ID), nil)
		r.Header.Set("X-Devour-Device", tc.fp)
		r.Header.Set("Range", tc.rangeHeader)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != tc.status || (tc.want != nil && !bytes.Equal(tc.want, data)) {
			t.Fatalf("download: status %d, want %d", res.StatusCode, tc.status)
		}
	}
	p := fmt.Sprintf("%s/%d", path, release.ID)
	if code, _ := e.do(t, admin, "POST", p+"/toggle?app_id=1", csrf, "1.2.3.4", `{"active":false}`); code != 200 {
		t.Fatalf("disable: %d", code)
	}
	if code, _ := e.do(t, admin, "DELETE", p+"?app_id=1", csrf, "1.2.3.4", ""); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if res, err := client.Get(t.Context(), release.Artifact.StorageName, ""); err == nil {
		res.Body.Close()
		t.Fatal("object not removed")
	}
}
