package managedhost

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awis/awis/internal/storage"
)

func TestAtomicVersionRegistrationRollsBackEarlierWrites(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("managed hosts require a dedicated non-root service UID")
	}
	dir, err := os.MkdirTemp(t.TempDir(), "owner-")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "runtime.db")
	lease, err := takeOwnership(path, Ownership{UID: os.Geteuid(), DedicatedUID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lease.close(); err != nil {
			t.Error(err)
		}
	}()

	ctx := t.Context()
	db, err := storage.OpenManagedSQLite(ctx, path, func(context.Context, *sql.Tx) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	entry := &approvedVersion{
		key: definitionKey{id: "rollback", version: "1.0.0"}, namespace: "test",
		raw: []byte("{}"), provenance: []byte("{}"),
	}
	// The first definition and provenance are valid SQL inserts. The second
	// definition hits the existing unique constraint in the same transaction.
	db, err = storage.OpenManagedSQLite(ctx, path, func(ctx context.Context, tx *sql.Tx) error {
		return registerMissing(ctx, tx, []*approvedVersion{entry, entry})
	})
	if db != nil {
		_ = db.Close()
	}
	if db != nil || err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed") {
		t.Fatalf("expected registration rollback, got %v", err)
	}

	db, err = storage.OpenManagedSQLite(ctx, path, func(ctx context.Context, tx *sql.Tx) error {
		for _, table := range []string{"workflow_definitions", "managed_host_versions"} {
			var rows int
			if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&rows); err != nil {
				return err
			}
			if rows != 0 {
				t.Errorf("%s retained %d interrupted writes", table, rows)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}
