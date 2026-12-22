package sqlite

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMigrateIdempotent(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "analytics.db"))
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close() error: %v", err)
		}
	})

	tests := []struct {
		name string
	}{
		{name: "first run on clean database"},
		{name: "second run on migrated database"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.Migrate(ctx); err != nil {
				t.Fatalf("Migrate() error: %v", err)
			}

			var versions int
			if err := db.sql.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = ?", "0001_bootstrap.sql").Scan(&versions); err != nil {
				t.Fatalf("count schema_migrations: %v", err)
			}
			if versions != 1 {
				t.Fatalf("schema_migrations rows for 0001_bootstrap.sql = %d, want 1", versions)
			}

			var meta int
			if err := db.sql.QueryRowContext(ctx, "SELECT COUNT(*) FROM app_meta WHERE key = ?", "schema_version").Scan(&meta); err != nil {
				t.Fatalf("count app_meta: %v", err)
			}
			if meta != 1 {
				t.Fatalf("app_meta rows for schema_version = %d, want 1", meta)
			}
		})
	}
}
