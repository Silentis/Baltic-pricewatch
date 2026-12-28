package db

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplayIgnoresOnlyIncompleteFinalFragment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	content := "{\"type\":\"product\",\"data\":{\"SKU\":\"406Z\",\"Title\":\"Lock 406Z\"}}\n{\"type\":"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p, err := d.ProductBySKU("406Z")
	if err != nil || p.Title != "Lock 406Z" {
		t.Fatalf("complete event was not replayed: product=%+v err=%v", p, err)
	}
}

func TestReplayRejectsCorruptCompleteRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	content := "not-json\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("expected a complete corrupt record to fail replay")
	}
}
