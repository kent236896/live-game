package storage

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"livegame/migrations"
)

type fakeSchema struct {
	tables map[string]bool
	done   map[string]bool
	runs   int
	failOn string
}

var (
	fakeCreate  = regexp.MustCompile(`^CREATE TABLE (\w+)`)
	fakeVersion = regexp.MustCompile(`VALUES \('([^']+)'`)
)

func (f *fakeSchema) applied(context.Context) (map[string]bool, error) { return f.done, nil }
func (f *fakeSchema) hasTable(_ context.Context, n string) (bool, error) {
	return f.tables[n], nil
}
func (f *fakeSchema) exec(_ context.Context, s string) error {
	f.runs++
	if f.failOn != "" && strings.Contains(s, f.failOn) {
		return errors.New("boom")
	}
	if m := fakeCreate.FindStringSubmatch(s); m != nil {
		f.tables[m[1]] = true
	}
	if m := fakeVersion.FindStringSubmatch(s); m != nil {
		f.done[m[1]] = true
	}
	return nil
}

func newFake() *fakeSchema {
	return &fakeSchema{tables: map[string]bool{}, done: map[string]bool{}}
}

func TestUpgradeAppliesOnceInOrder(t *testing.T) {
	all, err := migrations.All()
	if err != nil {
		t.Fatal(err)
	}
	f := newFake()
	got, err := upgrade(context.Background(), f, all)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "0001_fulfillment_outbox,0002_admin,0003_interactions,0004_app_secrets" {
		t.Fatalf("unexpected %v", got)
	}
	if !f.tables["lg_team_jobs"] || !f.tables["lg_admin_apps"] || !f.tables["lg_deliveries"] {
		t.Fatal("tables missing")
	}
	runs := f.runs
	got, err = upgrade(context.Background(), f, all)
	if err != nil || len(got) != 0 || f.runs != runs {
		t.Fatalf("second run should be a no-op: %v %v", got, err)
	}
}

func TestUpgradeRefusesPartialAndUnknown(t *testing.T) {
	all, _ := migrations.All()
	f := newFake()
	f.failOn = "lg_deliveries"
	if _, err := upgrade(context.Background(), f, all); err == nil {
		t.Fatal("expected failure")
	}
	f.failOn = ""
	runs := f.runs
	if _, err := upgrade(context.Background(), f, all); err == nil || f.runs != runs {
		t.Fatal("partial migration must not be retried")
	}
	g := newFake()
	g.done["9999_future"] = true
	if _, err := upgrade(context.Background(), g, all); err == nil {
		t.Fatal("unknown version must be refused")
	}
}

func TestAutoMigrateSwitch(t *testing.T) {
	t.Setenv("DB_AUTO_MIGRATE", "")
	if AutoMigrateEnabled(false) || !AutoMigrateEnabled(true) {
		t.Fatal("flag default")
	}
	t.Setenv("DB_AUTO_MIGRATE", "0")
	if AutoMigrateEnabled(true) {
		t.Fatal("env should disable")
	}
	t.Setenv("DB_AUTO_MIGRATE", "1")
	if !AutoMigrateEnabled(false) {
		t.Fatal("env should enable")
	}
}

func TestRollbackOnlyLatest(t *testing.T) {
	all, _ := migrations.All()
	for _, m := range all {
		if _, err := migrations.Down(m.Version); err != nil {
			t.Fatal(err)
		}
	}
	f := newFake()
	if _, err := upgrade(context.Background(), f, all); err != nil {
		t.Fatal(err)
	}
	if err := rollback(context.Background(), f, all, all[0].Version); err == nil {
		t.Fatal("must refuse rolling back an older version")
	}
	if err := rollback(context.Background(), f, all, all[len(all)-1].Version); err != nil {
		t.Fatal(err)
	}
}
