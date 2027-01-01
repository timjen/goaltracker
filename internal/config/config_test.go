package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Host != "" || c.Port != 8080 || c.Version != "dev" || c.Addr() != ":8080" ||
		c.DBPath != "/data/goaltracker.db" || c.TokensFile != "/config/tokens.txt" || c.MaxBlob != 4<<20 || c.PurgeDays != 30 || c.Origin() != "" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestValid(t *testing.T) {
	c, err := Load(env(map[string]string{"GOALTRACKER_HOST": "gt.tim.j6n.eu", "GOALTRACKER_PORT": "9000", "GOALTRACKER_VERSION": "v0.1.0"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Host != "gt.tim.j6n.eu" || c.Port != 9000 || c.Version != "v0.1.0" || c.Origin() != "https://gt.tim.j6n.eu" {
		t.Fatalf("unexpected config: %+v", c)
	}
}

func TestErrorsNameVariableNotValue(t *testing.T) {
	cases := map[string]map[string]string{
		"GOALTRACKER_HOST":       {"GOALTRACKER_HOST": "https://secret-value.example/"},
		"GOALTRACKER_PORT":       {"GOALTRACKER_PORT": "secret-value"},
		"GOALTRACKER_VERSION":    {"GOALTRACKER_VERSION": "secret value<script>"},
		"GOALTRACKER_MAX_BLOB":   {"GOALTRACKER_MAX_BLOB": "secret"},
		"GOALTRACKER_PURGE_DAYS": {"GOALTRACKER_PURGE_DAYS": "0"},
		"GOALTRACKER_DB_PATH":    {"GOALTRACKER_DB_PATH": "secret.db"},
	}
	for name, m := range cases {
		_, err := Load(env(m))
		if err == nil {
			t.Fatalf("%s: expected error", name)
		}
		if !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "secret") {
			t.Fatalf("%s: bad message %q", name, err)
		}
	}
}
