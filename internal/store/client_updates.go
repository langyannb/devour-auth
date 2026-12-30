package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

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
	ID                 int64
	AppID              int64
	ArtifactID         int64
	Channel            string
	Version            string
	Notes              string
	MinHostVersion     string
	Required           bool
	Active             bool
	CreatedBy          int64
	CreatedAt          int64
	Artifact           UpdateArtifact
	TargetFingerprints []string
}

type UpdateTarget struct {
	Fingerprint string
	GameNames   []string
	GameIDs     []string
	CardIDs     []int64
	Models      []string
	LastSeen    int64
}

func splitStrings(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	seen := map[string]bool{}
	out := []string{}
	for _, value := range strings.Split(raw, ",") {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func splitInt64(raw string) []int64 {
	out := []int64{}
	seen := map[int64]bool{}
	for _, item := range strings.Split(raw, ",") {
		var value int64
		if _, err := fmt.Sscan(strings.TrimSpace(item), &value); err == nil && value > 0 && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func (s *Store) validateUpdateFingerprints(ctx context.Context, appID int64, fingerprints []string) error {
	for _, fingerprint := range fingerprints {
		var count int64
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM devices d JOIN cards c ON c.id = d.card_id
			  WHERE d.fingerprint = ? AND c.app_id = ?`,
			fingerprint, appID).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}
	}
	return nil
}

func (s *Store) CreateUpdateRelease(ctx context.Context, artifact UpdateArtifact,
	release UpdateRelease, targets []string) (int64, int64, error) {
	if release.Channel == "test" && len(targets) == 0 {
		return 0, 0, ErrNotFound
	}
	if err := s.validateUpdateFingerprints(ctx, release.AppID, targets); err != nil {
		return 0, 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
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
	for _, fingerprint := range targets {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO update_release_devices(release_id, device_fingerprint)
			 VALUES(?,?)`, releaseID, fingerprint); err != nil {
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
	a.created_by, a.created_at, COALESCE(GROUP_CONCAT(t.device_fingerprint), '')`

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
	r.TargetFingerprints = splitStrings(targets)
	return r, nil
}

func (s *Store) ListUpdateReleases(ctx context.Context, appID int64) ([]UpdateRelease, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+updateReleaseCols+`
		   FROM update_releases r JOIN update_artifacts a ON a.id = r.artifact_id
		   LEFT JOIN update_release_devices t ON t.release_id = r.id
		  WHERE r.app_id = ?
		  GROUP BY r.id ORDER BY r.id DESC`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UpdateRelease{}
	for rows.Next() {
		r, err := scanUpdateRelease(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) resolveUpdate(ctx context.Context, appID int64, fingerprint, channel, component string) (UpdateRelease, error) {
	q := `SELECT ` + updateReleaseCols + `
		FROM update_releases r JOIN update_artifacts a ON a.id = r.artifact_id
		LEFT JOIN update_release_devices t ON t.release_id = r.id
		WHERE r.app_id=? AND r.active=1 AND r.channel=? AND a.component=?`
	args := []any{appID, channel, component}
	if channel == "test" {
		q += ` AND EXISTS (
			SELECT 1 FROM update_release_devices tx
			WHERE tx.release_id = r.id AND tx.device_fingerprint = ?)`
		args = append(args, fingerprint)
	}
	q += ` GROUP BY r.id ORDER BY r.created_at DESC, r.id DESC LIMIT 1`
	r, err := scanUpdateRelease(s.db.QueryRowContext(ctx, q, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return UpdateRelease{}, ErrNotFound
	}
	return r, err
}

// ResolveUpdateRelease 测试频道按设备码命中优先；否则落到最新正式版本。
func (s *Store) ResolveUpdateRelease(ctx context.Context, appID int64, fingerprint, component string) (UpdateRelease, error) {
	if fingerprint != "" {
		if r, err := s.resolveUpdate(ctx, appID, fingerprint, "test", component); err == nil {
			return r, nil
		} else if !errors.Is(err, ErrNotFound) {
			return UpdateRelease{}, err
		}
	}
	return s.resolveUpdate(ctx, appID, fingerprint, "production", component)
}

func (s *Store) resolveUpdateByID(ctx context.Context, appID, id int64, component string) (UpdateRelease, error) {
	r, err := scanUpdateRelease(s.db.QueryRowContext(ctx,
		`SELECT `+updateReleaseCols+`
		   FROM update_releases r JOIN update_artifacts a ON a.id = r.artifact_id
		   LEFT JOIN update_release_devices t ON t.release_id = r.id
		  WHERE r.id=? AND r.app_id=? AND r.active=1 AND a.component=? GROUP BY r.id`, id, appID, component))
	if errors.Is(err, sql.ErrNoRows) {
		return UpdateRelease{}, ErrNotFound
	}
	return r, err
}

func (s *Store) UpdateReleaseAccessible(ctx context.Context, appID int64, fingerprint string, releaseID int64, component string) (UpdateRelease, error) {
	r, err := s.resolveUpdateByID(ctx, appID, releaseID, component)
	if err != nil {
		return UpdateRelease{}, err
	}
	if r.Channel == "production" {
		return r, nil
	}
	for _, target := range r.TargetFingerprints {
		if target == fingerprint {
			return r, nil
		}
	}
	return UpdateRelease{}, ErrNotFound
}

func (s *Store) SetUpdateReleaseActive(ctx context.Context, appID, id int64, active bool) (bool, error) {
	value := 0
	if active {
		value = 1
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE update_releases SET active=? WHERE id=? AND app_id=?`, value, id, appID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteUpdateRelease 永久删除停用发布；仍被启用发布复用时拒绝。最后一条引用
// 删除前先调用 removeArtifact，文件删除失败则整笔回滚，避免留下孤儿包。
func (s *Store) DeleteUpdateRelease(ctx context.Context, appID, id int64,
	removeArtifact func(string) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var artifactID, active int64
	if err := tx.QueryRowContext(ctx,
		`SELECT artifact_id, active FROM update_releases WHERE id=? AND app_id=?`,
		id, appID).Scan(&artifactID, &active); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if active != 0 {
		return ErrConflict
	}
	var active_shared int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM update_releases
		  WHERE artifact_id=? AND id<>? AND active<>0`,
		artifactID, id).Scan(&active_shared); err != nil {
		return err
	}
	if active_shared > 0 {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM update_release_devices WHERE release_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM update_releases WHERE id=? AND app_id=?`, id, appID); err != nil {
		return err
	}
	var remaining int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM update_releases WHERE artifact_id=?`,
		artifactID).Scan(&remaining); err != nil {
		return err
	}
	if remaining == 0 {
		var storageName string
		if err := tx.QueryRowContext(ctx,
			`SELECT storage_name FROM update_artifacts WHERE id=?`,
			artifactID).Scan(&storageName); err != nil {
			return err
		}
		if removeArtifact == nil {
			return errors.New("删除安装包文件回调为空")
		}
		if err := removeArtifact(storageName); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM update_artifacts WHERE id=?`, artifactID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// UpdateUpdateRelease 只修改策略与测试设备，不改安装包、版本号、频道和摘要。
func (s *Store) UpdateUpdateRelease(ctx context.Context, appID, id int64, notes, minHost string,
	required, active bool, targets []string) (bool, error) {
	if err := s.validateUpdateFingerprints(ctx, appID, targets); err != nil {
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var channel string
	if err := tx.QueryRowContext(ctx,
		`SELECT channel FROM update_releases WHERE id=? AND app_id=?`,
		id, appID).Scan(&channel); errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if channel == "test" && len(targets) == 0 {
		return false, ErrNotFound
	}
	requiredInt, activeInt := 0, 0
	if required {
		requiredInt = 1
	}
	if active {
		activeInt = 1
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE update_releases SET notes=?, min_host_version=?, required=?, active=?
		  WHERE id=? AND app_id=?`,
		notes, minHost, requiredInt, activeInt, id, appID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if channel == "test" {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM update_release_devices WHERE release_id=?`, id); err != nil {
			return false, err
		}
		for _, fingerprint := range targets {
			if _, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO update_release_devices(release_id, device_fingerprint)
				 VALUES(?,?)`, id, fingerprint); err != nil {
				return false, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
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

// ListUpdateTargets 返回可按球球用户名/球球号/设备码搜索的设备候选。
func (s *Store) ListUpdateTargets(ctx context.Context, appID int64, keyword string, limit int) ([]UpdateTarget, error) {
	where := ` WHERE c.app_id = ?`
	args := []any{appID}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		where += ` AND (d.fingerprint LIKE ? OR COALESCE(p.game_name,'') LIKE ?
		                OR COALESCE(p.game_id,'') LIKE ?)`
		args = append(args, like, like, like)
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	query := `SELECT d.fingerprint,
	       COALESCE(GROUP_CONCAT(DISTINCT NULLIF(p.game_name,'')), ''),
	       COALESCE(GROUP_CONCAT(DISTINCT NULLIF(p.game_id,'')), ''),
	       COALESCE(GROUP_CONCAT(DISTINCT c.id), ''),
	       COALESCE(GROUP_CONCAT(DISTINCT TRIM(COALESCE(d.brand,'') || ' ' || COALESCE(d.model,''))), ''),
	       MAX(d.last_seen)
	  FROM devices d JOIN cards c ON c.id = d.card_id
	  LEFT JOIN client_profiles p ON p.device_id = d.id` + where +
		` GROUP BY d.fingerprint ORDER BY MAX(d.last_seen) DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, query, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UpdateTarget{}
	for rows.Next() {
		var target UpdateTarget
		var names, ids, cards, models string
		if err := rows.Scan(&target.Fingerprint, &names, &ids, &cards, &models, &target.LastSeen); err != nil {
			return nil, err
		}
		target.GameNames = splitStrings(names)
		target.GameIDs = splitStrings(ids)
		target.CardIDs = splitInt64(cards)
		target.Models = splitStrings(models)
		out = append(out, target)
	}
	return out, rows.Err()
}
