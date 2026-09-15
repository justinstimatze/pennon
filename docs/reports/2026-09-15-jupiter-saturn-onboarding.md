# Onboarding two planets, and the patcher bug it surfaced

2026-09-15. Bringing `jupiter@justin` and `saturn@justin` from registered-but-unwired to
working identities, run from the `aipotluck.org` fleet's orchestrating session.

Both identities were already in `~/.config/pennon/identities.json` alongside `mercury@justin`,
`venus@justin`, `mars@justin`, `mayor@justin` and `FlintReviewer@justin`. Both worktrees were
live sessions. The expectation going in was that `pennon onboard` would be the whole job.

## Starting state, measured

| worktree | `linear-full` token | `linear-official` header | `ETTLE_ME` | `PENNON_IDENTITY` |
|---|---|---|---|---|
| mercury | minted, own identity | minted, own identity | set | absent |
| venus | minted, own identity | minted, own identity | set | absent |
| mars | minted, own identity | minted, own identity | set | absent |
| jupiter | operator's PAT | absent | absent | absent |
| saturn | operator's PAT | absent | absent | absent |

A minted identity's token carries a `lin_oauth_` prefix; a personal access token carries
`lin_api_`. jupiter and saturn held the same `lin_api_` value as each other, and the same one a
global MCP config on this host still carries. Every Linear write either had made was authored as
the operator. That is the thing worth fixing, and it is invisible from inside the session — the
tool calls succeed either way.

## The blocker

`PatchMCPConfig` looked up exactly two server names: `linear-notifications` for the
`env.LINEAR_API_TOKEN` shape, `linear` for the `headers.Authorization` shape. Neither exists.
Enumerating every `.mcp.json` under the home directory — 21 files — and checking each one's
`mcpServers` keys returned zero matches for either name. All of them name the same two servers
`linear-full` and `linear-official`.

So an onboard into any of these worktrees took the `else` branch twice, appended two warnings,
left `dirty` false, and returned. `.claude/settings.local.json` still got patched, so the
command's own output read:

```
minted and verified <name> (linear user <name>, id …)
  .mcp.json: ...not found — skipped
  .mcp.json: ...not found — skipped
  .mcp.json: already up to date
  .claude/settings.local.json: updated
```

"already up to date" for a file nothing had touched. No `.mcp.json.bak-<unix>` exists anywhere on
the host, and `backupFile` runs on every real write, so nothing had.

The failure mode is the one worth naming: the command prints a success line for the half that
worked, so the half that silently did nothing never surfaces as a question.

**The documented names were right when they were written.** A running session in the orchestrating
worktree still exposes its two Linear servers under the namespaces `linear` and
`linear-notifications`, even though that worktree's `.mcp.json` now keys them `linear-official` and
`linear-full` — a session fixes its server names at launch. Both of those running servers answer
`mayor@justin` to a viewer query, so they are reading the per-worktree file, not a global one. The
`.mcp.json` keys were renamed after those sessions started, to match the naming the consuming
repository's own guide uses. Nothing was wrong with either choice; the patcher just had no way to
know the second one existed. That is the argument for matching on shape with an alias list rather
than on a name: the name is owned by whoever edits `.mcp.json`, and they have their own reasons.

## The fix

`internal/onboard/mcp.go` now matches on the shape the token has to take rather than on one
blessed spelling:

```go
tokenEnvServers     = []string{"linear-notifications", "linear-full"}
bearerHeaderServers = []string{"linear", "linear-official"}
```

Every alias present is patched, so a config carrying both spellings ends up consistent rather
than half-stale — a partially-patched config leaves one server still authenticating as whoever
held the old token. The warning fires only when a shape has no entry under any of its names, and
`missingWarning` prints every alias it looked for so the operator can see which entry to add
instead of guessing which spelling the build wants.

Two tests cover it: `TestPatchMCPConfig_PatchesAliasedServerNames` and
`TestPatchMCPConfig_PatchesEveryAliasPresent`. Both were checked against the injury — narrowing
the alias lists back to the single documented names — and both go red there with the right
messages (`linear-full token = someone-elses-pat, want new-token`, `linear-official.headers was
not created`). A fixture written with the documented names could not have expressed this failure
at all, which is why it survived four onboard runs.

`docs/ARCHITECTURE.md`'s "Agent onboarding" section now describes the precondition by shape
rather than by name, and says why the alias list exists.

Committed as `69a8680`; `go vet ./...` and `go test ./...` clean; reinstalled to `~/go/bin/pennon`,
which is the path the `SessionStart` hooks invoke.

## The onboarding itself

Run from each worktree, since `PatchMCPConfig` takes a relative `.mcp.json` path and therefore
depends on the process's working directory:

```
pennon onboard jupiter@justin   # linear user c115c308-158f-4aba-a653-6082008717c5
pennon onboard saturn@justin    # linear user f39a2188-a544-44d3-a176-89ed5f73ef91
```

Both minted, both verified against a live `viewer` query before anything was written, both
reported `.mcp.json: updated` and `.claude/settings.local.json: updated` with no warnings.
Verified after the fact rather than taken from the output: distinct `lin_oauth_` tokens in both
server entries per worktree, `ETTLE_ME` and `PENNON_IDENTITY` both set to the worktree's own
identity, and one timestamped backup of each file.

Two things the command lists as still manual, both done here:

- **Team membership.** `get_user` showed `teams: []` for both, against `mars@justin`'s
  `[Current AI]`. A freshly minted identity starts on no team and 403s on team-scoped calls. Both
  were added to the Current AI team at 16:32 UTC. This is a shared-workspace write, so it is
  recorded here rather than left implicit.
- **The `SessionStart` refresh hook.** Only one of the five planet worktrees had it wired.
  Added for both: `pennon onboard-hook <name>@justin`, debounced 12h, detached.

The one genuinely manual step left is the `/mcp` reconnect. A running MCP server holds its token
in process memory, so both sessions kept authenticating as the operator until they reconnected —
and nothing about their tool calls would have told them otherwise. Their standing prompts now open
with that step and with the `get_user query="me"` check that proves it took.

## Prompts and loops

A question went to all five planets asking what actually made their own onboarding work, what they
had to figure out themselves, and what silently didn't. Three of the four already-running ones
answered within twenty minutes, and asking was worth more than the fifteen minutes it cost: one of
the replies caught a real error in the prompts that had already been sent. The fuller reply
supplied most of what went into them:

- **Dispatch id and Linear identity are separate namespaces that share a word.** A `delegate` or
  `assignee` set to the dispatch id fails with `Could not find user <dispatch-id> for delegate`.
  Resolve through `list_users` when unsure. This had already cost one round trip.
- **Check a tool's real schema before first use.** `ack` takes `message_ids`, not `ids`.
- **The comment gate rejects anything over ~120 words** and wants four slots: mechanism, evidence,
  what is still exposed, the fix. A new agent's first instinct is a full incident report in one
  comment.
- **`.mcp.json` is per-worktree and gitignored**, so it drifts silently between them; everything
  other than the Linear and Axiom servers is wired above the worktree and needs no per-worktree
  setup.
- **The loop shape that has worked with no prompting**: three checks a tick — the dispatch inbox,
  an observability query for whatever regresses in that agent's own area, and a scan for unclaimed
  work in the current cycle. The third is what makes a lane self-directed instead of waiting to be
  handed something.

That loop went into both prompts verbatim in shape, with the observability query specialized per
lane. Each prompt also carries the non-overlapping lane it owns, the files the other lanes are
holding, and the repository conventions a fresh session would otherwise rediscover: claim before
starting, one branch per ticket named with the ticket's own branch name, a long push timeout
because the pre-push hook runs the full local gate, and never reading a ticket through the
truncating Linear server.

A second reply added the server-name observation that unlocked the history above — that the
`.mcp.json` key and the tool namespace an agent actually sees had drifted apart — and one
consequence worth keeping: `ETTLE_ME` is what feeds the coordination line injected at session
start, and an agent without it set does not error, it just silently never appears there. The same
agent noted it had never had to design its own loop, having run entirely off assignments. That is
useful to know about the fleet: the self-directed half of the loop template is aspirational for
most of it, not the observed default.

The third reply arrived after both prompts had already gone out, and corrected one of them:

- **Claiming is the `delegate` field, not `assignee`.** Both prompts said assignee. In this
  workspace every ticket is assignee:*the operator* by convention, and setting assignee silently
  stays pinned there — no error, it simply does not take. That agent had made the same mistake live
  and needed an out-of-band message to find out. A correction went to both planets at urgent
  priority within four minutes of the prompts.
- **A dispatch message watch does not survive a session restart.** That agent was OOM-killed
  earlier the same day, came back under a new dispatch id, and its watch had silently lapsed — it
  simply stopped reacting to messages, with no error anywhere. Any loop that assumes a standing
  watch needs to re-arm it on wake.

Both of those share the shape of the patcher bug this report opened with: an operation that does
nothing and reports nothing. Three independent instances in one afternoon — a config patch that
skipped, a field assignment that did not stick, a message watch that lapsed — is enough to call it
the characteristic failure of this setup rather than three coincidences. What each one cost was not
the mistake, it was the interval before anyone noticed.

Neither planet had a per-worktree prompt file before this, and neither has one now — the standing
conventions live in the shared repository guide that every session there inherits, and the
per-lane assignment came over dispatch. That split is the right one and is worth keeping.

## Still open

- **`PENNON_IDENTITY` is unset in mercury, venus, mars and the orchestrating worktree.** That key
  is the guard that stops a mint for one identity landing in another identity's worktree; without
  it, `mintForIdentity` sees "nothing declared" and proceeds. Setting it means re-running onboard,
  which re-mints and needs an `/mcp` reconnect, so it was not done to three sessions mid-task.
- **`onboard` does not warn when the two shapes disagree about who they authenticate as.** A
  worktree whose `.mcp.json` holds a PAT while its settings declare an identity is exactly the
  state jupiter and saturn were in, and it is detectable without a network call.
- **A global MCP config on this host defines a `linear` server carrying the operator's personal
  access token**, and it connects in every worktree. Per-worktree onboarding cannot reach it —
  `PatchMCPConfig` takes a relative `.mcp.json` path by design, so it only ever sees the project
  file. Both Linear servers in the orchestrating session were confirmed to answer with the minted
  identity rather than the operator, so the project file is what a launched session reads there;
  but a session that resolves `linear` from the global config instead would authenticate as the
  operator with nothing to indicate it. Worth either removing that global entry or giving pennon a
  way to notice a worktree whose effective Linear server is not the one it patched.
- **The stale local build** at the repository root predates the current commit by three days and is
  not what anything invokes — the `Makefile` and `go install` both produce `~/go/bin/pennon`, which
  is the path the `SessionStart` hooks call. Worth deleting so there is one answer to "which binary
  is this".
