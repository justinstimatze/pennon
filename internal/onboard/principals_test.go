package onboard

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHumanFromIdentityName(t *testing.T) {
	cases := []struct {
		name    string
		wantHum string
		wantOK  bool
	}{
		{"venus@justin", "justin", true},
		{"mercury@justin", "justin", true},
		{"Code Reviewer Flint", "", false},
		{"trailing@", "", false},
		{"@leading", "leading", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			human, ok := HumanFromIdentityName(c.name)
			if ok != c.wantOK || human != c.wantHum {
				t.Errorf("HumanFromIdentityName(%q) = (%q, %v), want (%q, %v)", c.name, human, ok, c.wantHum, c.wantOK)
			}
		})
	}
}

func TestLoadPrincipals_MissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "principals.json") // never created

	principals, err := LoadPrincipals(path)
	if err != nil {
		t.Fatalf("LoadPrincipals: %v", err)
	}
	if len(principals) != 0 {
		t.Errorf("principals = %v, want empty map", principals)
	}
}

func TestLoadPrincipals_MalformedFile(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, "principals.json", `{not valid json`)

	if _, err := LoadPrincipals(path); err == nil {
		t.Fatal("expected an error for malformed JSON")
	}
}

func TestLoadPrincipals_ValidFile(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, "principals.json", `{
  "justin": {"user_id": "user-justin", "inbox_token": "inbox-tok"},
  "mercury": {"user_id": "user-mercury"}
}`)

	principals, err := LoadPrincipals(path)
	if err != nil {
		t.Fatalf("LoadPrincipals: %v", err)
	}
	if len(principals) != 2 {
		t.Fatalf("principals = %v, want 2 entries", principals)
	}
	justin := principals["justin"]
	if justin.UserID != "user-justin" || justin.InboxToken != "inbox-tok" {
		t.Errorf("principals[justin] = %+v, want user-justin/inbox-tok", justin)
	}
	mercury := principals["mercury"]
	if mercury.UserID != "user-mercury" || mercury.InboxToken != "" {
		t.Errorf("principals[mercury] = %+v, want user-mercury with no inbox token", mercury)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("fixture file should still exist: %v", statErr)
	}
}
