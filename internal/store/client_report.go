package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

const (
	// MaxLogSessionsPerDevice 每台设备保留的最近会话数，写入新会话时清理更旧的。
	// shortcut: 固定保留最近 5 个会话，日志需求变长再改成按字节配额。
	MaxLogSessionsPerDevice = 5
	// MaxLogChunksPerSession 单个会话最多块数（客户端每块 ≤32KB，8MB 上限与日志文件一致）。
	MaxLogChunksPerSession = 256
)

// ClientProfile 客户端上报的玩家资料（球球用户名/球球号）。
type ClientProfile struct {
	DeviceID  int64
	CardID    int64
	GameName  string
	GameID    string
	UpdatedAt int64
}

// UpsertClientProfileTx 写入玩家资料；空字符串不覆盖已有值。
func (s *Store) UpsertClientProfileTx(ctx context.Context, tx *sql.Tx, deviceID, cardID int64,
	gameName, gameID string, now int64) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO client_profiles(device_id, card_id, game_name, game_id, updated_at)
		 VALUES(?,?,?,?,?)
		 ON CONFLICT(device_id) DO UPDATE SET
		   card_id   = excluded.card_id,
		   game_name = CASE WHEN excluded.game_name != '' THEN excluded.game_name ELSE client_profiles.game_name END,
		   game_id   = CASE WHEN excluded.game_id   != '' THEN excluded.game_id   ELSE client_profiles.game_id END,
		   updated_at = excluded.updated_at`,
		deviceID, cardID, gameName, gameID, now)
	return err
}

// PutClientLogChunkTx 幂等写入一块日志（同设备同会话同 seq 覆盖），并限制会话数量。
func (s *Store) PutClientLogChunkTx(ctx context.Context, tx *sql.Tx, deviceID, cardID int64,
	session, kind string, seq int, content string, now int64) error {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO client_log_chunks(device_id, session, seq, card_id, kind, content, uploaded_at)
		 VALUES(?,?,?,?,?,?,?)
		 ON CONFLICT(device_id, session, seq) DO UPDATE SET
		   card_id = excluded.card_id, kind = excluded.kind,
		   content = excluded.content, uploaded_at = excluded.uploaded_at`,
		deviceID, session, seq, cardID, kind, content, now); err != nil {
		return err
	}
	if seq != 0 {
		return nil
	}
	// 新会话首块：清掉超出保留数的旧会话。
	_, err := tx.ExecContext(ctx,
		`DELETE FROM client_log_chunks
		  WHERE device_id = ?
		    AND session NOT IN (
		      SELECT session FROM client_log_chunks WHERE device_id = ?
		      GROUP BY session ORDER BY MAX(uploaded_at) DESC LIMIT ?)`,
		deviceID, deviceID, MaxLogSessionsPerDevice)
	return err
}

// UserAccountRow 管理端「账号管理」一行：设备 + 卡 + 玩家资料 + 日志摘要。
type UserAccountRow struct {
	DeviceID         int64
	CardID           int64
	Fingerprint      string
	Model            string
	Brand            string
	OS               string
	AppVersion       string
	FirstSeen        int64
	LastSeen         int64
	Banned           int64
	UnboundAt        sql.NullInt64
	Kami             string
	Kind             string
	Status           string
	ExpireAt         int64
	Note             string
	GameName         string
	GameID           string
	ProfileUpdatedAt int64
	LogSessions      int64
	CrashSessions    int64
	LogBytes         int64
	LastLogAt        int64
}

const userAccountSelect = `SELECT d.id, d.card_id, d.fingerprint, COALESCE(d.model,''), COALESCE(d.brand,''),
       COALESCE(d.os,''), COALESCE(d.app_version,''), d.first_seen, d.last_seen, d.banned, d.unbound_at,
       c.kami, c.kind, c.status, c.expire_at, COALESCE(c.note,''),
       COALESCE(p.game_name,''), COALESCE(p.game_id,''), COALESCE(p.updated_at,0),
       COALESCE(l.sessions,0), COALESCE(l.crashes,0), COALESCE(l.bytes,0), COALESCE(l.last_at,0)
  FROM devices d
  JOIN cards c ON c.id = d.card_id
  LEFT JOIN client_profiles p ON p.device_id = d.id
  LEFT JOIN (
    SELECT device_id, COUNT(DISTINCT session) AS sessions,
           COUNT(DISTINCT CASE WHEN kind = 'crash' THEN session END) AS crashes,
           SUM(LENGTH(CAST(content AS BLOB))) AS bytes, MAX(uploaded_at) AS last_at
      FROM client_log_chunks GROUP BY device_id
  ) l ON l.device_id = d.id`

func scanUserAccount(sc interface{ Scan(...any) error }) (UserAccountRow, error) {
	var r UserAccountRow
	err := sc.Scan(&r.DeviceID, &r.CardID, &r.Fingerprint, &r.Model, &r.Brand,
		&r.OS, &r.AppVersion, &r.FirstSeen, &r.LastSeen, &r.Banned, &r.UnboundAt,
		&r.Kami, &r.Kind, &r.Status, &r.ExpireAt, &r.Note,
		&r.GameName, &r.GameID, &r.ProfileUpdatedAt,
		&r.LogSessions, &r.CrashSessions, &r.LogBytes, &r.LastLogAt)
	return r, err
}

// ListUserAccounts 管理端用户账号列表：可按应用与关键字（球球名/球球号/卡密/设备码）筛选。
func (s *Store) ListUserAccounts(ctx context.Context, appID int64, keyword string, limit, offset int) ([]UserAccountRow, int64, error) {
	where := " WHERE 1=1"
	var args []any
	if appID > 0 {
		where += " AND c.app_id = ?"
		args = append(args, appID)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		where += ` AND (COALESCE(p.game_name,'') LIKE ? OR COALESCE(p.game_id,'') LIKE ?
		           OR c.kami LIKE ? OR d.fingerprint LIKE ?)`
		args = append(args, like, like, like, like)
	}
	var total int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM devices d JOIN cards c ON c.id = d.card_id
		 LEFT JOIN client_profiles p ON p.device_id = d.id`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx,
		userAccountSelect+where+` ORDER BY d.last_seen DESC, d.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []UserAccountRow
	for rows.Next() {
		r, err := scanUserAccount(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// UserAccountByDevice 单台设备的账号详情（不存在返回 ErrNotFound）。
func (s *Store) UserAccountByDevice(ctx context.Context, deviceID int64) (UserAccountRow, error) {
	r, err := scanUserAccount(s.db.QueryRowContext(ctx,
		userAccountSelect+` WHERE d.id = ?`, deviceID))
	if errors.Is(err, sql.ErrNoRows) {
		return UserAccountRow{}, ErrNotFound
	}
	return r, err
}

// ClientLogSession 一次客户端会话的日志摘要。
type ClientLogSession struct {
	Session string
	Kind    string // log / crash
	Chunks  int64
	Bytes   int64
	FirstAt int64
	LastAt  int64
}

// ListClientLogSessions 某台设备上报过的日志会话，最新在前。
func (s *Store) ListClientLogSessions(ctx context.Context, deviceID int64) ([]ClientLogSession, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT session, MAX(kind), COUNT(*), SUM(LENGTH(CAST(content AS BLOB))) AS bytes,
		        MIN(uploaded_at), MAX(uploaded_at)
		   FROM client_log_chunks WHERE device_id = ?
		  GROUP BY session ORDER BY MAX(uploaded_at) DESC`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ClientLogSession
	for rows.Next() {
		var l ClientLogSession
		if err := rows.Scan(&l.Session, &l.Kind, &l.Chunks, &l.Bytes, &l.FirstAt, &l.LastAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ClientLogContent 拼接某个会话的全部日志块；不存在返回空串。
func (s *Store) ClientLogContent(ctx context.Context, deviceID int64, session string) (string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT content FROM client_log_chunks WHERE device_id = ? AND session = ? ORDER BY seq`,
		deviceID, session)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var chunk string
		if err := rows.Scan(&chunk); err != nil {
			return "", err
		}
		b.WriteString(chunk)
	}
	return b.String(), rows.Err()
}
