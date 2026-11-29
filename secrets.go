package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"snag/internal/config"
	"snag/internal/platform"
)

// storedSecrets is the single protected envelope held by the Secrets backend.
// macOS has one Keychain slot, so both credentials live in one JSON value;
// this also keeps the layout identical on Windows (DPAPI).
type storedSecrets struct {
	AIKey          string `json:"aiKey,omitempty"`
	CatboxUserhash string `json:"catboxUserhash,omitempty"`
}

func isProtectedSecret(v string) bool {
	return strings.HasPrefix(v, "dpapi:") || strings.HasPrefix(v, "keychain:")
}

// loadSecrets accepts every historical layout: plaintext in either field, a
// platform-protected single secret, or the current JSON envelope. It never
// logs the value itself.
func loadSecrets(cfg config.Settings, sec platform.Secrets) (storedSecrets, error) {
	var out storedSecrets
	if sec == nil {
		return out, errors.New("secret storage is unavailable")
	}
	if cfg.AIKey != "" {
		plain := cfg.AIKey
		if isProtectedSecret(plain) {
			p, err := sec.Unprotect(plain)
			if err != nil {
				return out, err
			}
			plain = p
		}
		var env storedSecrets
		if err := json.Unmarshal([]byte(plain), &env); err == nil && (env.AIKey != "" || env.CatboxUserhash != "") {
			return env, nil
		}
		out.AIKey = plain // legacy: the AI key itself was stored (or protected)
	}
	if cfg.CatboxUserhash != "" {
		h := cfg.CatboxUserhash
		if isProtectedSecret(h) {
			p, err := sec.Unprotect(h)
			if err != nil {
				return out, err
			}
			h = p
		}
		out.CatboxUserhash = h
	}
	return out, nil
}

// saveSecrets rewrites both credentials as one protected envelope and removes
// the legacy plaintext field. The caller must hold no store lock.
func saveSecrets(st *config.Store, sec platform.Secrets, in storedSecrets) error {
	if st == nil || sec == nil {
		return errors.New("secret storage is unavailable")
	}
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	enc, err := sec.Protect(string(b))
	if err != nil {
		return err
	}
	cfg := st.Get()
	cfg.AIKey = enc
	cfg.CatboxUserhash = ""
	cfg.CatboxUserhashSet = false
	_, err = st.Set(cfg)
	return err
}

// migrateSecrets runs once at startup. A failure is reported to the caller but
// is not fatal: legacy values remain readable and usable by loadSecrets, and
// there is no retry loop that could hammer a failing OS keychain.
func migrateSecrets(st *config.Store, sec platform.Secrets) error {
	cfg := st.Get()
	if cfg.AIKey == "" && cfg.CatboxUserhash == "" {
		return nil
	}
	if cfg.CatboxUserhash == "" && isProtectedSecret(cfg.AIKey) && sec != nil {
		plain, err := sec.Unprotect(cfg.AIKey)
		if err != nil {
			return err
		}
		var env storedSecrets
		if json.Unmarshal([]byte(plain), &env) == nil && (env.AIKey != "" || env.CatboxUserhash != "") {
			return nil // already migrated
		}
	}
	in, err := loadSecrets(cfg, sec)
	if err != nil {
		return err
	}
	if err := saveSecrets(st, sec, in); err != nil {
		return fmt.Errorf("persist migrated secrets: %w", err)
	}
	slog.Info("secrets: migrated saved credentials to OS-protected storage")
	return nil
}
