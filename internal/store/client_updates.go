package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ---------- 客户档案 ----------

type ClientAccount struct {
	ID        int64
	AppID     int64
	Label     string
	Note      string
	CreatedAt int64
	UpdatedAt int64
	CardCount int64
	CardIDs   []int64
}

const clientAccountCols = `a.id, a.app_id, a.label, a.note, a.created_at, a.updated_at,
	COUNT(c.id), COALESCE(GROUP_CONCAT(c.id), '')`

func scanClientAccount(sc interface{ Scan(...any) error }) (ClientAccount, error) {
	var a ClientAccount
	var cards string
	if err := sc.Scan(&a.ID, &a.AppID, &a.Label, &a.Note, &a.CreatedAt,
		&a.UpdatedAt, &a.CardCount, &cards); err != nil {
		return ClientAccount{}, err
	}
	if cards != "" {
		for _, raw := range strings.Split(cards, ",") {
			var id int64
			if _, err := fmt.Sscan(raw, &id); err == nil {
				a.CardIDs = append(a.CardIDs, id)
			}
		}
	}
	return a, nil
}

func (s *Store) ListClientAccounts(ctx context.Context, appID int64, keyword string,
	limit, offset int) ([]ClientAccount, int64, error) {
	where := " WHERE 1=1"
	var args []any
	if appID > 0 {
		where += " AND a.app_id = ?"
		args = append(args, appID)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		where += ` AND (a.label LIKE ? OR a.note LIKE ? OR EXISTS (
			SELECT 1 FROM cards cx WHERE cx.client_account_id = a.id
			  AND (cx.kami LIKE ? OR CAST(cx.id AS TEXT) LIKE ?)))`
		args = append(args, like, like, like, like)
	}
	var total int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM client_accounts a`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+clientAccountCols+`
		   FROM client_accounts a LEFT JOIN cards c ON c.client_account_id = a.id`+
			where+` GROUP BY a.id ORDER BY a.updated_at DESC, a.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []ClientAccount
	for rows.Next() {
		a, err := scanClientAccount(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

func (s *Store) CreateClientAccount(ctx context.Context, appID int64, label, note string, now int64) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO client_accounts(app_id, label, note, created_at, updated_at)
		 VALUES(?,?,?,?,?)`, appID, label, note, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateClientAccount(ctx context.Context, appID, id int64, label, note string, now int64) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE client_accounts SET label=?, note=?, updated_at=? WHERE id=? AND app_id=?`,
		label, note, now, id, appID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// BindCardToClientAccount 把一张卡迁到指定客户档案；档案和卡必须属于同一应用。
func (s *Store) BindCardToClientAccount(ctx context.Context, appID, cardID, accountID, now int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var cardApp, accountApp int64
	if err := tx.QueryRowContext(ctx,
		`SELECT app_id, client_account_id FROM cards WHERE id=?`,
		cardID).Scan(&cardApp, new(sql.NullInt64)); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx,
		`SELECT app_id FROM client_accounts WHERE id=?`,
		accountID).Scan(&accountApp); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if cardApp != appID || accountApp != appID {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE cards SET client_account_id=? WHERE id=?`, accountID, cardID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE client_accounts SET updated_at=? WHERE id=?`, now, accountID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- 热更新包 ----------

type UpdateArtifact struct {
	ID          int64
	AppID       int64
	Component   string
	FileName    string
	StorageName string
	SizeBytes   int64
	SHA256      string
	CreatedBy   int64
	CreatedAt   int64
}

type UpdateRelease struct {
	ID             int64
	AppID          int64
	ArtifactID     int64
	Channel        string
	Version        string
	Notes          string
	MinHostVersion string
	Required       bool
	Active         bool
	CreatedBy      int64
	CreatedAt      int64
	Artifact       UpdateArtifact
	TargetIDs      []int64
}

func (s *Store) CreateUpdateRelease(ctx context.Context, artifact UpdateArtifact,
	release UpdateRelease, targets []int64) (int64, int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	if release.Channel == "test" {
		for _, accountID := range targets {
			var n int64
			if err := tx.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM client_accounts WHERE id=? AND app_id=?`,
				accountID, release.AppID).Scan(&n); err != nil {
				return 0, 0, err
			}
			if n == 0 {
				return 0, 0, ErrNotFound
			}
		}
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO update_artifacts(app_id, component, file_name, storage_name, size_bytes,
		   sha256, created_by, created_at) VALUES(?,?,?,?,?,?,?,?)`,
		artifact.AppID, artifact.Component, artifact.FileName, artifact.StorageName,
		artifact.SizeBytes, artifact.SHA256, artifact.CreatedBy, artifact.CreatedAt)
	if err != nil {
		return 0, 0, err
	}
	artifactID, err := res.LastInsertId()
	if err != nil {
		return 0, 0, err
	}
	active := 0
	if release.Active {
		active = 1
	}
	required := 0
	if release.Required {
		required = 1
	}
	res, err = tx.ExecContext(ctx,
		`INSERT INTO update_releases(app_id, artifact_id, channel, version, notes,
		   min_host_version, required, active, created_by, created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?)`,
		release.AppID, artifactID, release.Channel, release.Version, release.Notes,
		release.MinHostVersion, required, active, release.CreatedBy, release.CreatedAt)
	if err != nil {
		return 0, 0, err
	}
	releaseID, err := res.LastInsertId()
	if err != nil {
		return 0, 0, err
	}
	for _, accountID := range targets {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO update_release_targets(release_id, client_account_id)
			 VALUES(?,?)`, releaseID, accountID); err != nil {
			return 0, 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return artifactID, releaseID, nil
}

const updateReleaseCols = `r.id, r.app_id, r.artifact_id, r.channel, r.version, r.notes,
	r.min_host_version, r.required, r.active, r.created_by, r.created_at,
	a.id, a.app_id, a.component, a.file_name, a.storage_name, a.size_bytes, a.sha256,
	a.created_by, a.created_at, COALESCE(GROUP_CONCAT(t.client_account_id), '')`

func scanUpdateRelease(sc interface{ Scan(...any) error }) (UpdateRelease, error) {
	var r UpdateRelease
	var required, active int64
	var targets string
	if err := sc.Scan(&r.ID, &r.AppID, &r.ArtifactID, &r.Channel, &r.Version, &r.Notes,
		&r.MinHostVersion, &required, &active, &r.CreatedBy, &r.CreatedAt,
		&r.Artifact.ID, &r.Artifact.AppID, &r.Artifact.Component, &r.Artifact.FileName,
		&r.Artifact.StorageName, &r.Artifact.SizeBytes, &r.Artifact.SHA256,
		&r.Artifact.CreatedBy, &r.Artifact.CreatedAt, &targets); err != nil {
		return UpdateRelease{}, err
	}
	r.Required = required != 0
	r.Active = active != 0
	for _, raw := range strings.Split(targets, ",") {
		if raw == "" {
			continue
		}
		var id int64
		if _, err := fmt.Sscan(raw, &id); err == nil {
			r.TargetIDs = append(r.TargetIDs, id)
		}
	}
	return r, nil
}

func (s *Store) ListUpdateReleases(ctx context.Context, appID int64) ([]UpdateRelease, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+updateReleaseCols+`
		   FROM update_releases r JOIN update_artifacts a ON a.id = r.artifact_id
		   LEFT JOIN update_release_targets t ON t.release_id = r.id
		  WHERE r.app_id = ?
		  GROUP BY r.id ORDER BY r.id DESC`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UpdateRelease
	for rows.Next() {
		r, err := scanUpdateRelease(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) resolveUpdate(ctx context.Context, appID, accountID int64, channel string) (UpdateRelease, error) {
	q := `SELECT ` + updateReleaseCols + `
		FROM update_releases r JOIN update_artifacts a ON a.id = r.artifact_id
		LEFT JOIN update_release_targets t ON t.release_id = r.id
		WHERE r.app_id=? AND r.active=1 AND r.channel=?`
	args := []any{appID, channel}
	if channel == "test" {
		q += ` AND EXISTS (
			SELECT 1 FROM update_release_targets tx
			WHERE tx.release_id = r.id AND tx.client_account_id = ?)`
		args = append(args, accountID)
	}
	q += ` GROUP BY r.id ORDER BY r.created_at DESC, r.id DESC LIMIT 1`
	r, err := scanUpdateRelease(s.db.QueryRowContext(ctx, q, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return UpdateRelease{}, ErrNotFound
	}
	return r, err
}

// ResolveUpdateRelease 测试频道优先；没有命中测试档案时落到最新正式版本。
func (s *Store) ResolveUpdateRelease(ctx context.Context, appID, accountID int64) (UpdateRelease, error) {
	if accountID > 0 {
		if r, err := s.resolveUpdate(ctx, appID, accountID, "test"); err == nil {
			return r, nil
		} else if !errors.Is(err, ErrNotFound) {
			return UpdateRelease{}, err
		}
	}
	return s.resolveUpdate(ctx, appID, accountID, "production")
}

func (s *Store) UpdateReleaseAccessible(ctx context.Context, appID, accountID, releaseID int64) (UpdateRelease, error) {
	r, err := s.resolveByID(ctx, appID, releaseID)
	if err != nil {
		return UpdateRelease{}, err
	}
	if r.Channel == "production" {
		return r, nil
	}
	for _, id := range r.TargetIDs {
		if id == accountID {
			return r, nil
		}
	}
	return UpdateRelease{}, ErrNotFound
}

func (s *Store) resolveByID(ctx context.Context, appID, id int64) (UpdateRelease, error) {
	r, err := scanUpdateRelease(s.db.QueryRowContext(ctx,
		`SELECT `+updateReleaseCols+`
		   FROM update_releases r JOIN update_artifacts a ON a.id = r.artifact_id
		   LEFT JOIN update_release_targets t ON t.release_id = r.id
		  WHERE r.id=? AND r.app_id=? AND r.active=1 GROUP BY r.id`, id, appID))
	if errors.Is(err, sql.ErrNoRows) {
		return UpdateRelease{}, ErrNotFound
	}
	return r, err
}

func (s *Store) SetUpdateReleaseActive(ctx context.Context, appID, id int64, active bool) (bool, error) {
	v := 0
	if active {
		v = 1
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE update_releases SET active=? WHERE id=? AND app_id=?`, v, id, appID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// PromoteUpdateRelease 生成独立正式发布记录，复用同一个 artifact，不覆盖测试记录。
func (s *Store) PromoteUpdateRelease(ctx context.Context, appID, releaseID, adminID, now int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var artifactID, required int64
	var version, notes, minHost string
	err = tx.QueryRowContext(ctx,
		`SELECT artifact_id, version, notes, min_host_version, required
		   FROM update_releases WHERE id=? AND app_id=? AND channel='test'`,
		releaseID, appID).
		Scan(&artifactID, &version, &notes, &minHost, &required)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO update_releases(app_id, artifact_id, channel, version, notes,
		   min_host_version, required, active, created_by, created_at)
		 VALUES(?,?, 'production', ?, ?, ?, ?, 1, ?, ?)`,
		appID, artifactID, version, notes, minHost, required, adminID, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}
