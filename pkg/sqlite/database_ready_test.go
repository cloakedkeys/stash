package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/stashapp/stash/pkg/database"
)

func TestBeginUninitialisedDatabase(t *testing.T) {
	ctx := context.Background()

	db := NewDatabase()
	if _, err := db.Begin(ctx, false); !errors.Is(err, database.ErrDatabaseNotInitialized) {
		t.Errorf("Begin() error = %v, want %v", err, database.ErrDatabaseNotInitialized)
	}
	if _, _, err := db.WithDatabase(ctx); !errors.Is(err, database.ErrDatabaseNotInitialized) {
		t.Errorf("WithDatabase() error = %v, want %v", err, database.ErrDatabaseNotInitialized)
	}

	// simulate Open having found an old schema
	db.schemaVersion = appSchemaVersion - 1
	var migrationErr *database.MigrationNeededError
	if _, _, err := db.WithDatabase(ctx); !errors.As(err, &migrationErr) {
		t.Errorf("WithDatabase() error = %v, want MigrationNeededError", err)
	}
	if _, err := db.Begin(ctx, false); !errors.As(err, &migrationErr) {
		t.Errorf("Begin() error = %v, want MigrationNeededError", err)
	}
	if _, err := db.Begin(ctx, true); !errors.As(err, &migrationErr) {
		t.Errorf("Begin() error = %v, want MigrationNeededError", err)
	}
}
