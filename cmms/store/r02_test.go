package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// R-02, written first (M-06): does modernc.org/sqlite accept a unique
// partial index over a VIRTUAL generated column, and an upsert whose
// conflict target names that partial index? The whole dedup design rests on
// it; design/07 has a fallback if not.
func TestR02PartialIndexUpsertOnGeneratedColumn(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "r02.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range []string{
		`CREATE TABLE wo (
			id INTEGER PRIMARY KEY, site TEXT, point TEXT, alarm_type TEXT, status TEXT,
			is_active INTEGER GENERATED ALWAYS AS (status IN ('open','in_progress')) VIRTUAL,
			event_count INTEGER NOT NULL DEFAULT 1)`,
		`CREATE UNIQUE INDEX wo_one_active ON wo (site, point, alarm_type) WHERE is_active = 1`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("schema refused: %v", err)
		}
	}
	upsert := `INSERT INTO wo (site, point, alarm_type, status) VALUES ('s','d/p','a','open')
		ON CONFLICT (site, point, alarm_type) WHERE is_active = 1
		DO UPDATE SET event_count = event_count + 1
		RETURNING id, event_count`
	var id1, id2, n int
	if err := db.QueryRow(upsert).Scan(&id1, &n); err != nil || n != 1 {
		t.Fatalf("first upsert: id %d count %d err %v", id1, n, err)
	}
	// Moving to in_progress keeps it active (R1): the upsert must hit it.
	if _, err := db.Exec(`UPDATE wo SET status='in_progress' WHERE id=?`, id1); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(upsert).Scan(&id2, &n); err != nil || id2 != id1 || n != 2 {
		t.Fatalf("second upsert: id %d (want %d) count %d err %v", id2, id1, n, err)
	}
	// Closing frees the slot: the next occurrence is a new row.
	if _, err := db.Exec(`UPDATE wo SET status='closed' WHERE id=?`, id1); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(upsert).Scan(&id2, &n); err != nil || id2 == id1 || n != 1 {
		t.Fatalf("after close: id %d count %d err %v", id2, n, err)
	}
	// And a plain duplicate insert of an active row is refused by the index.
	if _, err := db.Exec(`INSERT INTO wo (site, point, alarm_type, status) VALUES ('s','d/p','a','open')`); err == nil {
		t.Fatal("second active row accepted: index not enforced")
	}
}
