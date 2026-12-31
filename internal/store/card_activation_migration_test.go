package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestBackfillCardActivationFromDevice(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	appID, err := st.CreateApp(ctx, "devour", "Devour", 1000)
	if err != nil {
		t.Fatal(err)
	}
	policyID, err := st.CreatePolicy(ctx, Policy{
		AppID: appID, Code: "forever", Name: "永久", Kind: KindForever,
		DeviceLimit: 1, ConcurrentLimit: 1, HeartbeatSec: 600,
		Active: 1, CreatedAt: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := st.DB().ExecContext(ctx,
		`INSERT INTO cards(app_id, kami, policy_id, kind, status, device_limit, snapshot_json, created_at)
		 VALUES(?,?,?,?,?,?,?,?)`,
		appID, "K-LEGACY", policyID, KindForever, CardUnused, 1, "{}", 1100)
	if err != nil {
		t.Fatal(err)
	}
	cardID, _ := res.LastInsertId()
	if _, err := st.DB().ExecContext(ctx,
		`INSERT INTO devices(card_id, fingerprint, first_seen, last_seen)
		 VALUES(?,?,?,?)`, cardID, "DEVICE-1", 1700000000, 1700000100); err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/025_backfill_card_activation.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, string(body)); err != nil {
		t.Fatal(err)
	}
	var activated int64
	var status string
	if err := st.DB().QueryRowContext(ctx,
		`SELECT activated_at, status FROM cards WHERE id=?`, cardID).
		Scan(&activated, &status); err != nil {
		t.Fatal(err)
	}
	if activated != 1700000000 || status != CardActive {
		t.Fatalf("回填结果不对: activated=%d status=%s", activated, status)
	}
}
