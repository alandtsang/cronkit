package mysql

import (
	"context"
	"strings"
	"testing"
)

func TestEmbeddedMigrations(t *testing.T) {
	list, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 6 {
		t.Fatalf("migration count: %d", len(list))
	}
	for i, m := range list {
		if len(m.checksum) != 64 || !strings.HasPrefix(m.sql, "CREATE TABLE IF NOT EXISTS ") || strings.Count(m.sql, ";") != 1 {
			t.Fatalf("invalid migration: %s", m.name)
		}
		if i > 0 && list[i-1].name >= m.name {
			t.Fatal("migration order")
		}
	}
}

func TestMigrateNilDB(t *testing.T) {
	if err := Migrate(context.Background(), nil); err == nil {
		t.Fatal("accepted nil database")
	}
}
