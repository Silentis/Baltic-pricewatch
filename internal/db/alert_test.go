package db

import (
	"path/filepath"
	"testing"
)

func TestAlertsCanResolveAndReopen(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.AddAlert("406Z", "shop_lv", "undercut_4cena", "below threshold", 20); err != nil {
		t.Fatal(err)
	}
	if err := d.ResolveAlert("406Z", "shop_lv", "undercut_4cena"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddAlert("406Z", "shop_lv", "undercut_4cena", "below threshold again", 19); err != nil {
		t.Fatal(err)
	}
	open, err := d.OpenAlerts()
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0][3] != "below threshold again" {
		t.Fatalf("expected one reopened alert, got %#v", open)
	}
}
