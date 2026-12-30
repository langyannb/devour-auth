package clientauth

import (
	"context"
	"strings"

	"github.com/langyannb/devour-auth/internal/apierr"
	"github.com/langyannb/devour-auth/internal/store"
)

// SessionCard 返回 access 令牌对应的客户端会话与卡密，供下载校验和资料上报共用。
func (s *Service) SessionCard(ctx context.Context, accessToken string) (store.ClientSession, store.Card, error) {
	if strings.TrimSpace(accessToken) == "" {
		return store.ClientSession{}, store.Card{}, apierr.New(apierr.Unauthorized, "缺少访问令牌")
	}
	tx, err := s.st.DB().BeginTx(ctx, nil)
	if err != nil {
		return store.ClientSession{}, store.Card{}, err
	}
	defer tx.Rollback()
	return s.sessionCardTx(ctx, tx, accessToken, s.now().Unix())
}

const (
	// MaxLogTextBytes 单块日志上限；客户端按整行切成 ≤32KB 上传。
	MaxLogTextBytes = 48 << 10
	// maxLogFieldBytes 玩家名/球球号等展示字段的长度上限。
	maxLogFieldBytes = 128
)

// LogReport 客户端日志上报请求体（/v1/logs）。
type LogReport struct {
	Session    string `json:"session"`
	Kind       string `json:"kind"` // log（默认）| crash
	Seq        int    `json:"seq"`
	Text       string `json:"text"`
	AppVersion string `json:"app_version"`
	Player     struct {
		Name string `json:"name"`
		ID   string `json:"id"`
	} `json:"player"`
}

// ReportLogs 校验收报：access 令牌有效、会话未吊销、卡仍可用；同 seq 覆盖幂等。
func (s *Service) ReportLogs(ctx context.Context, accessToken string, req LogReport) error {
	if strings.TrimSpace(accessToken) == "" {
		return apierr.New(apierr.Unauthorized, "缺少访问令牌")
	}
	if !validSessionID(req.Session) {
		return apierr.New(apierr.BadInput, "session 不合法")
	}
	if req.Seq < 0 || req.Seq >= store.MaxLogChunksPerSession {
		return apierr.New(apierr.BadInput, "seq 超出范围")
	}
	if len(req.Text) > MaxLogTextBytes {
		return apierr.New(apierr.BadInput, "单块日志过大")
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = "log"
	}
	if kind != "log" && kind != "crash" {
		return apierr.New(apierr.BadInput, "kind 不合法")
	}
	name := truncateBytes(strings.TrimSpace(req.Player.Name), maxLogFieldBytes)
	id := truncateBytes(strings.TrimSpace(req.Player.ID), maxLogFieldBytes)
	appVersion := truncateBytes(strings.TrimSpace(req.AppVersion), 32)

	now := s.now().Unix()
	tx, err := s.st.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	sess, _, err := s.sessionCardTx(ctx, tx, accessToken, now)
	if err != nil {
		return err
	}
	if name != "" || id != "" || appVersion != "" {
		if err := s.st.UpsertClientProfileTx(ctx, tx, sess.DeviceID, sess.CardID, name, id, now); err != nil {
			return err
		}
	}
	if req.Text != "" {
		if err := s.st.PutClientLogChunkTx(ctx, tx, sess.DeviceID, sess.CardID, req.Session, kind, req.Seq, req.Text, now); err != nil {
			return err
		}
	}
	if err := s.st.TouchDeviceTx(ctx, tx, sess.DeviceID, now); err != nil {
		return err
	}
	return tx.Commit()
}

func validSessionID(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func truncateBytes(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	// 按字符边界截断，避免切坏多字节 UTF-8。
	cut := limit
	for cut > 0 && (value[cut]&0xC0) == 0x80 {
		cut--
	}
	return value[:cut]
}
