package onboard

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// PatchResult reports what a patch function actually did: whether it
// wrote anything, and any keys it couldn't touch because the config
// didn't have the shape it expected.
type PatchResult struct {
	Changed  bool
	Warnings []string
}

// Server names this patches, by the SHAPE the token has to take rather
// than by one blessed spelling. A worktree names its Linear servers
// whatever its own .mcp.json already says, and the two conventions on
// this host disagree: pennon's docs say "linear-notifications" and
// "linear", every aipotluck.org worktree says "linear-full" and
// "linear-official". Patching only the documented pair meant an onboard
// there warned twice and wired nothing, silently — measured 2026-09-15,
// no .mcp.json on this host carried either documented name, while four
// worktrees carried the other pair holding hand-copied tokens.
//
// Every alias present is patched, so a config carrying both spellings
// ends up consistent instead of half-stale. A warning is emitted only
// when none of a group's aliases exist at all.
var (
	// The token goes in env.LINEAR_API_TOKEN (a stdio server reading a PAT).
	// linear-strict added 2026-09-27, closing a gap its own HANDOFF.md had
	// tracked as waiting on pennon: it reads process.env.LINEAR_API_TOKEN
	// directly (confirmed by reading linear-strict/src/config.ts) and was
	// never in this list, so onboarding never wired it a token at all.
	tokenEnvServers = []string{"linear-notifications", "linear-full", "linear-strict"}
	// The token goes in headers.Authorization as a plain bearer.
	bearerHeaderServers = []string{"linear", "linear-official"}
)

// PatchMCPConfig wires a freshly minted token into a worktree's own
// .mcp.json: env.LINEAR_API_TOKEN on the PAT-shaped server, and
// headers.Authorization on Linear's hosted server, which accepts a plain
// bearer header with no separate OAuth handshake (found live 2026-09-10,
// see docs/ARCHITECTURE.md "Agent onboarding"). The names each of those
// can go by are in tokenEnvServers and bearerHeaderServers above.
//
// Reads the whole file into map[string]any rather than a typed struct
// so every server entry and field this doesn't know about survives
// untouched — the same idiom used across this codebase's sibling tools
// for this exact problem (be-my-geminis' mergeClaudeJSON, plancheck's
// setupMCP). A missing file, or a missing server entry inside it, is
// reported as a warning and skipped rather than invented from nothing —
// this function patches what's there, it doesn't scaffold new config.
func PatchMCPConfig(path, token string) (PatchResult, error) {
	var result PatchResult

	mode := os.FileMode(0o600)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s does not exist yet — skipped", path))
			return result, nil
		}
		return result, fmt.Errorf("read %s: %w", path, err)
	}
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode()
	}

	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return result, fmt.Errorf("parse %s: %w", path, err)
	}

	servers, _ := cfg["mcpServers"].(map[string]any)
	if servers == nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("%s has no mcpServers — skipped", path))
		return result, nil
	}

	dirty := false

	found := 0
	for _, name := range tokenEnvServers {
		entry, ok := servers[name].(map[string]any)
		if !ok {
			continue
		}
		found++
		env, _ := entry["env"].(map[string]any)
		if env == nil {
			env = map[string]any{}
			entry["env"] = env
		}
		if env["LINEAR_API_TOKEN"] != token {
			env["LINEAR_API_TOKEN"] = token
			dirty = true
		}
	}
	if found == 0 {
		result.Warnings = append(result.Warnings, missingWarning(tokenEnvServers))
	}

	found = 0
	want := "Bearer " + token
	for _, name := range bearerHeaderServers {
		entry, ok := servers[name].(map[string]any)
		if !ok {
			continue
		}
		found++
		headers, _ := entry["headers"].(map[string]any)
		if headers == nil {
			headers = map[string]any{}
			entry["headers"] = headers
		}
		if headers["Authorization"] != want {
			headers["Authorization"] = want
			dirty = true
		}
	}
	if found == 0 {
		result.Warnings = append(result.Warnings, missingWarning(bearerHeaderServers))
	}

	if !dirty {
		return result, nil
	}

	if err := backupFile(path, unixNow); err != nil {
		return result, err
	}

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return result, fmt.Errorf("marshal %s: %w", path, err)
	}
	if err := AtomicWriteFile(path, append(out, '\n'), mode); err != nil {
		return result, err
	}
	result.Changed = true
	return result, nil
}

// PatchLinearStrictPrincipal wires which human an identity acts for into
// the one server that reads it — linear-strict's own claim tool needs it
// to refuse claiming a ticket assigned to someone else (see
// docs/ARCHITECTURE.md "Trust model"). Unlike PatchMCPConfig's two groups
// above, this targets exactly one server by name rather than a shape
// several servers share — PrincipalUserID/InboxToken are linear-strict's
// own concept; no other Linear MCP wrapper has a reason to read them.
// Warns rather than fails when the linear-strict entry is absent — the
// same "patches what's there" contract as PatchMCPConfig.
func PatchLinearStrictPrincipal(path string, principal Principal) (PatchResult, error) {
	var result PatchResult

	mode := os.FileMode(0o600)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s does not exist yet — skipped", path))
			return result, nil
		}
		return result, fmt.Errorf("read %s: %w", path, err)
	}
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode()
	}

	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return result, fmt.Errorf("parse %s: %w", path, err)
	}

	servers, _ := cfg["mcpServers"].(map[string]any)
	entry, ok := servers["linear-strict"].(map[string]any)
	if !ok {
		result.Warnings = append(result.Warnings, `mcpServers "linear-strict" not found — skipped`)
		return result, nil
	}

	env, _ := entry["env"].(map[string]any)
	if env == nil {
		env = map[string]any{}
		entry["env"] = env
	}

	dirty := false
	if env["LINEAR_PRINCIPAL_ID"] != principal.UserID {
		env["LINEAR_PRINCIPAL_ID"] = principal.UserID
		dirty = true
	}
	if principal.InboxToken != "" && env["LINEAR_PRINCIPAL_TOKEN"] != principal.InboxToken {
		env["LINEAR_PRINCIPAL_TOKEN"] = principal.InboxToken
		dirty = true
	}
	if !dirty {
		return result, nil
	}

	if err := backupFile(path, unixNow); err != nil {
		return result, err
	}

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return result, fmt.Errorf("marshal %s: %w", path, err)
	}
	if err := AtomicWriteFile(path, append(out, '\n'), mode); err != nil {
		return result, err
	}
	result.Changed = true
	return result, nil
}

func unixNow() int64 { return time.Now().Unix() }

// missingWarning names every alias that was looked for, so the operator
// can see which entry to add rather than guessing which spelling this
// build expects.
func missingWarning(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = `"` + n + `"`
	}
	return fmt.Sprintf("mcpServers %s not found — skipped", strings.Join(quoted, " or "))
}
