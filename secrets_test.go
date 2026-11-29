package main

import (
	"errors"
	"strings"
	"testing"

	"snag/internal/config"
)

type fakeSecrets struct {
	value string
	fail  bool
}

func (f *fakeSecrets) Protect(s string) (string, error) {
	if f.fail {
		return "", errors.New("keychain unavailable")
	}
	f.value = s
	return "dpapi:fake", nil
}

func (f *fakeSecrets) Unprotect(string) (string, error) {
	if f.fail {
		return "", errors.New("keychain unavailable")
	}
	return f.value, nil
}

func testStore(t *testing.T) *config.Store {
	t.Helper()
	st, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestMaskedNeverReturnsSecrets(t *testing.T) {
	cfg := config.Settings{AIKey: "dpapi:cipher", CatboxUserhash: "super-secret-hash"}
	got := masked(cfg)
	if got.AIKey != "saved" {
		t.Errorf("AIKey leaked: %q", got.AIKey)
	}
	if got.CatboxUserhash != "" {
		t.Errorf("userhash leaked: %q", got.CatboxUserhash)
	}
	if !got.CatboxUserhashSet {
		t.Error("configured flag should be true")
	}
	cfg.CatboxUserhash = ""
	if masked(cfg).CatboxUserhashSet {
		t.Error("configured flag should be false for an empty hash")
	}
}

func TestLegacyPlaintextSecretsAreMigrated(t *testing.T) {
	st := testStore(t)
	cfg := st.Get()
	cfg.AIKey = "legacy-ai-key"
	cfg.CatboxUserhash = "legacy-userhash"
	if _, err := st.Set(cfg); err != nil {
		t.Fatal(err)
	}

	sec := &fakeSecrets{}
	if err := migrateSecrets(st, sec); err != nil {
		t.Fatalf("migration failed: %v", err)
	}
	stored := st.Get()
	if stored.AIKey != "dpapi:fake" || stored.CatboxUserhash != "" {
		t.Fatalf("wrong persisted layout: %+v", stored)
	}
	loaded, err := loadSecrets(stored, sec)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AIKey != "legacy-ai-key" || loaded.CatboxUserhash != "legacy-userhash" {
		t.Fatalf("secrets changed during migration: %+v", loaded)
	}

	// Migration is one-shot and must not rewrite a protected value.
	before := sec.value
	if err := migrateSecrets(st, sec); err != nil {
		t.Fatalf("second migration failed: %v", err)
	}
	if sec.value != before {
		t.Fatal("second migration rewrote the protected envelope")
	}
}

func TestMigrationFailureLeavesLegacyValues(t *testing.T) {
	st := testStore(t)
	cfg := st.Get()
	cfg.AIKey = "legacy-ai-key"
	cfg.CatboxUserhash = "legacy-userhash"
	if _, err := st.Set(cfg); err != nil {
		t.Fatal(err)
	}
	sec := &fakeSecrets{fail: true}
	if err := migrateSecrets(st, sec); err == nil {
		t.Fatal("migration should report keychain failure")
	}
	if got := st.Get(); got.AIKey != "legacy-ai-key" || got.CatboxUserhash != "legacy-userhash" {
		t.Fatalf("migration failure lost settings: %+v", got)
	}
	// Legacy values remain readable through any working backend later.
	loaded := st.Get()
	if loaded.AIKey == "" || !strings.Contains(loaded.AIKey, "legacy") {
		t.Fatal("legacy key was not preserved")
	}
}

func TestSaveSecretsKeepsBothValues(t *testing.T) {
	st := testStore(t)
	sec := &fakeSecrets{}
	if err := saveSecrets(st, sec, storedSecrets{AIKey: "k", CatboxUserhash: "h"}); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadSecrets(st.Get(), sec)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AIKey != "k" || loaded.CatboxUserhash != "h" {
		t.Fatalf("envelope round trip failed: %+v", loaded)
	}
}
