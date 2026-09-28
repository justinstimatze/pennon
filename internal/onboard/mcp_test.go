package onboard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeFixture(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPatchMCPConfig_SetsBothTokens(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{
  "mcpServers": {
    "linear-notifications": {"type": "stdio", "command": "npx", "env": {"LINEAR_API_TOKEN": "old-token"}},
    "linear": {"type": "http", "url": "https://mcp.linear.app/mcp"},
    "someOtherServer": {"type": "stdio", "command": "whatever"}
  }
}`)

	result, err := PatchMCPConfig(path, "new-token")
	if err != nil {
		t.Fatalf("PatchMCPConfig: %v", err)
	}
	if !result.Changed {
		t.Error("Changed = false, want true")
	}
	if len(result.Warnings) != 0 {
		t.Errorf("Warnings = %v, want none", result.Warnings)
	}

	var cfg map[string]any
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	servers := cfg["mcpServers"].(map[string]any)

	notif := servers["linear-notifications"].(map[string]any)
	if got := notif["env"].(map[string]any)["LINEAR_API_TOKEN"]; got != "new-token" {
		t.Errorf("linear-notifications token = %v, want new-token", got)
	}

	linear := servers["linear"].(map[string]any)
	headers, ok := linear["headers"].(map[string]any)
	if !ok {
		t.Fatal("linear.headers was not created")
	}
	if got := headers["Authorization"]; got != "Bearer new-token" {
		t.Errorf("linear.headers.Authorization = %v, want Bearer new-token", got)
	}
	if linear["url"] != "https://mcp.linear.app/mcp" {
		t.Error("linear.url was disturbed")
	}

	if _, ok := servers["someOtherServer"]; !ok {
		t.Error("unrelated server entry was dropped")
	}

	matches, _ := filepath.Glob(path + ".bak-*")
	if len(matches) != 1 {
		t.Errorf("expected exactly one backup file, got %v", matches)
	}
}

// The aliased spelling is not a hypothetical: it is what every
// aipotluck.org worktree actually ships, and before this case existed an
// onboard there warned twice and wired nothing while reporting success
// on the settings half. A fixture using the documented names could never
// express that failure.
func TestPatchMCPConfig_PatchesAliasedServerNames(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{
  "mcpServers": {
    "axiom": {"type": "http", "url": "https://mcp.axiom.co/mcp"},
    "linear-full": {"type": "stdio", "command": "npx", "env": {"LINEAR_API_TOKEN": "someone-elses-pat"}},
    "linear-official": {"type": "http", "url": "https://mcp.linear.app/mcp"}
  }
}`)

	result, err := PatchMCPConfig(path, "new-token")
	if err != nil {
		t.Fatalf("PatchMCPConfig: %v", err)
	}
	if !result.Changed {
		t.Error("Changed = false, want true")
	}
	if len(result.Warnings) != 0 {
		t.Errorf("Warnings = %v, want none — both aliases are present", result.Warnings)
	}

	var cfg map[string]any
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	servers := cfg["mcpServers"].(map[string]any)

	full := servers["linear-full"].(map[string]any)
	if got := full["env"].(map[string]any)["LINEAR_API_TOKEN"]; got != "new-token" {
		t.Errorf("linear-full token = %v, want new-token", got)
	}

	official := servers["linear-official"].(map[string]any)
	headers, ok := official["headers"].(map[string]any)
	if !ok {
		t.Fatal("linear-official.headers was not created")
	}
	if got := headers["Authorization"]; got != "Bearer new-token" {
		t.Errorf("linear-official.headers.Authorization = %v, want Bearer new-token", got)
	}
	if _, ok := servers["axiom"]; !ok {
		t.Error("unrelated server entry was dropped")
	}
}

// A config carrying both spellings must end up consistent. Patching only
// the first match would leave the other holding a stale token that still
// authenticates as whoever last held it.
func TestPatchMCPConfig_PatchesEveryAliasPresent(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{
  "mcpServers": {
    "linear-notifications": {"env": {"LINEAR_API_TOKEN": "stale"}},
    "linear-full": {"env": {"LINEAR_API_TOKEN": "stale"}},
    "linear-strict": {"env": {"LINEAR_API_TOKEN": "stale"}},
    "linear": {"headers": {"Authorization": "Bearer stale"}},
    "linear-official": {"headers": {"Authorization": "Bearer stale"}}
  }
}`)

	if _, err := PatchMCPConfig(path, "fresh"); err != nil {
		t.Fatalf("PatchMCPConfig: %v", err)
	}

	var cfg map[string]any
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	servers := cfg["mcpServers"].(map[string]any)

	for _, name := range []string{"linear-notifications", "linear-full", "linear-strict"} {
		entry := servers[name].(map[string]any)
		if got := entry["env"].(map[string]any)["LINEAR_API_TOKEN"]; got != "fresh" {
			t.Errorf("%s token = %v, want fresh", name, got)
		}
	}
	for _, name := range []string{"linear", "linear-official"} {
		entry := servers[name].(map[string]any)
		if got := entry["headers"].(map[string]any)["Authorization"]; got != "Bearer fresh" {
			t.Errorf("%s Authorization = %v, want Bearer fresh", name, got)
		}
	}
}

func TestPatchMCPConfig_NoopWhenAlreadyCorrect(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{
  "mcpServers": {
    "linear-notifications": {"env": {"LINEAR_API_TOKEN": "tok"}},
    "linear": {"headers": {"Authorization": "Bearer tok"}}
  }
}`)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	result, err := PatchMCPConfig(path, "tok")
	if err != nil {
		t.Fatalf("PatchMCPConfig: %v", err)
	}
	if result.Changed {
		t.Error("Changed = true, want false when the token already matches")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("file was rewritten despite being a no-op")
	}

	matches, _ := filepath.Glob(path + ".bak-*")
	if len(matches) != 0 {
		t.Errorf("no-op run should not create a backup, got %v", matches)
	}
}

func TestPatchMCPConfig_MissingServerEntriesWarnButDoNotError(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{"mcpServers": {"unrelated": {"type": "stdio"}}}`)

	result, err := PatchMCPConfig(path, "tok")
	if err != nil {
		t.Fatalf("PatchMCPConfig: %v", err)
	}
	if result.Changed {
		t.Error("Changed = true, want false — nothing recognizable to patch")
	}
	if len(result.Warnings) != 2 {
		t.Errorf("Warnings = %v, want 2 (linear and linear-notifications both missing)", result.Warnings)
	}
}

func TestPatchLinearStrictPrincipal_SetsBothEnvVars(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{
  "mcpServers": {
    "linear-strict": {"env": {"LINEAR_API_TOKEN": "tok"}}
  }
}`)

	result, err := PatchLinearStrictPrincipal(path, Principal{UserID: "user-justin", InboxToken: "inbox-tok"})
	if err != nil {
		t.Fatalf("PatchLinearStrictPrincipal: %v", err)
	}
	if !result.Changed {
		t.Error("Changed = false, want true")
	}

	var cfg map[string]any
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	env := cfg["mcpServers"].(map[string]any)["linear-strict"].(map[string]any)["env"].(map[string]any)
	if got := env["LINEAR_PRINCIPAL_ID"]; got != "user-justin" {
		t.Errorf("LINEAR_PRINCIPAL_ID = %v, want user-justin", got)
	}
	if got := env["LINEAR_PRINCIPAL_TOKEN"]; got != "inbox-tok" {
		t.Errorf("LINEAR_PRINCIPAL_TOKEN = %v, want inbox-tok", got)
	}
}

func TestPatchLinearStrictPrincipal_OmitsTokenWhenEmpty(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{
  "mcpServers": {
    "linear-strict": {"env": {"LINEAR_API_TOKEN": "tok"}}
  }
}`)

	if _, err := PatchLinearStrictPrincipal(path, Principal{UserID: "user-mercury"}); err != nil {
		t.Fatalf("PatchLinearStrictPrincipal: %v", err)
	}

	var cfg map[string]any
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	env := cfg["mcpServers"].(map[string]any)["linear-strict"].(map[string]any)["env"].(map[string]any)
	if got := env["LINEAR_PRINCIPAL_ID"]; got != "user-mercury" {
		t.Errorf("LINEAR_PRINCIPAL_ID = %v, want user-mercury", got)
	}
	if _, ok := env["LINEAR_PRINCIPAL_TOKEN"]; ok {
		t.Errorf("LINEAR_PRINCIPAL_TOKEN should be absent when InboxToken is empty, got %v", env["LINEAR_PRINCIPAL_TOKEN"])
	}
}

func TestPatchLinearStrictPrincipal_MissingServerWarnsNotFails(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{"mcpServers": {"unrelated": {"type": "stdio"}}}`)

	result, err := PatchLinearStrictPrincipal(path, Principal{UserID: "user-justin"})
	if err != nil {
		t.Fatalf("PatchLinearStrictPrincipal: %v", err)
	}
	if result.Changed {
		t.Error("Changed = true, want false — no linear-strict entry to patch")
	}
	if len(result.Warnings) != 1 {
		t.Errorf("Warnings = %v, want exactly one", result.Warnings)
	}
}

func TestPatchLinearStrictPrincipal_NoopWhenAlreadyCorrect(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, ".mcp.json", `{
  "mcpServers": {
    "linear-strict": {"env": {"LINEAR_PRINCIPAL_ID": "user-justin", "LINEAR_PRINCIPAL_TOKEN": "inbox-tok"}}
  }
}`)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	result, err := PatchLinearStrictPrincipal(path, Principal{UserID: "user-justin", InboxToken: "inbox-tok"})
	if err != nil {
		t.Fatalf("PatchLinearStrictPrincipal: %v", err)
	}
	if result.Changed {
		t.Error("Changed = true, want false when both values already match")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("file was rewritten despite being a no-op")
	}

	matches, _ := filepath.Glob(path + ".bak-*")
	if len(matches) != 0 {
		t.Errorf("no-op run should not create a backup, got %v", matches)
	}
}

func TestPatchMCPConfig_MissingFileSkipsWithoutError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".mcp.json") // never created

	result, err := PatchMCPConfig(path, "tok")
	if err != nil {
		t.Fatalf("PatchMCPConfig: %v", err)
	}
	if result.Changed {
		t.Error("Changed = true, want false for a file that doesn't exist")
	}
	if len(result.Warnings) != 1 {
		t.Errorf("Warnings = %v, want exactly one", result.Warnings)
	}
}
