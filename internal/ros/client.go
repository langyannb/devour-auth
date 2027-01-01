// Package ros stores hot-update artifacts in a public-read, path-style S3 bucket.
package ros

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

type Config struct {
	Endpoint, Region, Bucket, AccessKey, SecretKey string
}

const (
	Prefix  = "devour-updates/"
	Staging = Prefix + "staging/"
	Objects = Prefix + "objects/"
	MaxSize = 64 << 20
)

var (
	validName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,61}[a-z0-9]$`)
	validKey  = regexp.MustCompile(`^devour-updates/(staging|objects)/[0-9a-f]{32}\.so$`)
	emptyHash = fmt.Sprintf("%x", sha256.Sum256(nil))
)

type Client struct {
	base, region, bucket string
	credentials          aws.Credentials
	http                 http.Client
	signer               *v4.Signer
}

// A partially configured deployment must never silently resume local uploads.
func New(cfg Config) (*Client, error) {
	if cfg == (Config{}) {
		return nil, nil
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") ||
		!validName.MatchString(cfg.Bucket) || strings.Contains(cfg.Bucket, "..") ||
		!validName.MatchString(cfg.Region) || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, errors.New("雨云 ROS 配置不完整或无效，请检查 HTTPS 端点、区域、桶名和密钥")
	}
	return &Client{
		base: "https://" + u.Host + "/" + cfg.Bucket + "/", bucket: cfg.Bucket, region: cfg.Region,
		credentials: aws.Credentials{AccessKeyID: cfg.AccessKey, SecretAccessKey: cfg.SecretKey},
		signer:      v4.NewSigner(),
		http: http.Client{
			Timeout:       3 * time.Minute,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *Client) request(ctx context.Context, method, key string, body io.Reader, n int64) (*http.Request, error) {
	if !validKey.MatchString(key) || n < 0 || n > MaxSize {
		return nil, errors.New("无效的热更新对象或大小")
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+key, body)
	if err != nil {
		return nil, errors.New("创建 ROS 请求失败")
	}
	req.ContentLength = n
	return req, nil
}

// Keep upstream response bodies, signed URLs and credentials out of errors.
func (c *Client) do(req *http.Request, digest string) (*http.Response, error) {
	req.Header.Set("X-Amz-Content-Sha256", digest)
	if err := c.signer.SignHTTP(req.Context(), c.credentials, req, digest, "s3", c.region, time.Now()); err != nil {
		return nil, errors.New("ROS 请求签名失败")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("ROS 连接失败")
	}
	if res.StatusCode/100 != 2 && !(req.Method == "DELETE" && res.StatusCode == 404) &&
		!(req.Method == "GET" && res.StatusCode == 416 && req.Header.Get("Range") != "") {
		res.Body.Close()
		return nil, fmt.Errorf("ROS %s HTTP %d", req.Method, res.StatusCode)
	}
	return res, nil
}

func (c *Client) Presign(ctx context.Context, key string, size int64) (string, error) {
	if !strings.HasPrefix(key, Staging) || size <= 0 {
		return "", errors.New("只能直传到临时目录")
	}
	req, err := c.request(ctx, "PUT", key, nil, size)
	if err != nil {
		return "", err
	}
	req.URL.RawQuery = "X-Amz-Expires=600"
	// Browsers set Content-Length from the File; bind the exact size to the signature.
	signed, _, err := c.signer.PresignHTTP(ctx, c.credentials, req, "UNSIGNED-PAYLOAD", "s3", c.region, time.Now())
	if err != nil {
		return "", errors.New("生成雨云上传地址失败")
	}
	return signed, nil
}

func (c *Client) Put(ctx context.Context, key string, body io.Reader, size int64, digest string) error {
	req, err := c.request(ctx, "PUT", key, body, size)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	res, err := c.do(req, digest)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// Freeze the upload at a different key before validation. A still-valid PUT
// URL can never change the object a release points to.
func (c *Client) Copy(ctx context.Context, source, dest string) error {
	if !validKey.MatchString(source) || !strings.HasPrefix(source, Staging) || !strings.HasPrefix(dest, Objects) {
		return errors.New("无效的热更新复制路径")
	}
	req, err := c.request(ctx, "PUT", dest, nil, 0)
	if err != nil {
		return err
	}
	req.Header.Set("X-Amz-Copy-Source", "/"+c.bucket+"/"+source)
	res, err := c.do(req, emptyHash)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	// S3 can report a failed copy in a 200 response.
	var result struct {
		XMLName xml.Name `xml:"CopyObjectResult"`
		ETag    string   `xml:"ETag"`
	}
	if xml.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&result) != nil || result.ETag == "" {
		return errors.New("雨云对象复制失败")
	}
	return nil
}

func (c *Client) Get(ctx context.Context, key, byteRange string) (*http.Response, error) {
	req, err := c.request(ctx, "GET", key, nil, 0)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	return c.do(req, emptyHash)
}

func (c *Client) Delete(ctx context.Context, key string) error {
	req, err := c.request(ctx, "DELETE", key, nil, 0)
	if err != nil {
		return err
	}
	res, err := c.do(req, emptyHash)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// Probe with harmless bytes, never with a real package. Writing and deleting
// require credentials, while anonymous reads must return the same bytes.
func (c *Client) CheckPublic(ctx context.Context, prefix string) (err error) {
	var raw [16]byte
	rand.Read(raw[:])
	key := prefix + hex.EncodeToString(raw[:]) + ".so"
	const probe = "devour storage check"
	if err := c.Put(ctx, key, strings.NewReader(probe), int64(len(probe)), fmt.Sprintf("%x", sha256.Sum256([]byte(probe)))); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		err = errors.Join(err, c.Delete(cleanup, key))
	}()
	res, err := c.Get(ctx, key, "")
	if err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(len(probe)+1)))
	res.Body.Close()
	if err != nil || string(b) != probe {
		return errors.New("雨云对象回读失败")
	}
	req, err := c.request(ctx, "GET", key, nil, 0)
	if err != nil {
		return err
	}
	req.URL.User = nil
	req.Header.Del("X-Amz-Content-Sha256")
	anon, err := c.http.Do(req)
	if err != nil {
		return errors.New("无法验证雨云桶权限")
	}
	got, readErr := io.ReadAll(io.LimitReader(anon.Body, int64(len(probe)+1)))
	anon.Body.Close()
	if anon.StatusCode != http.StatusOK || readErr != nil || string(got) != probe {
		return fmt.Errorf("雨云对象匿名读取失败，HTTP %d；请开启桶的公开读", anon.StatusCode)
	}
	return nil
}
