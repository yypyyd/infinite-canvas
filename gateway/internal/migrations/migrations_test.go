package migrations

import "testing"

func TestMigrationsLoadInStrictVersionOrder(t *testing.T) {
	items, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}
	if len(items) < 54 {
		t.Fatalf("expected at least 54 migrations, got %d", len(items))
	}
	for i := 1; i < len(items); i++ {
		if items[i].Version <= items[i-1].Version {
			t.Fatalf("migrations not strictly ordered at %d: %d <= %d", i, items[i].Version, items[i-1].Version)
		}
	}
	if items[len(items)-1].Version != 54 {
		t.Fatalf("expected latest migration version 54, got %d (%s)", items[len(items)-1].Version, items[len(items)-1].Filename)
	}
}
