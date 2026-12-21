# lazydiff

Terminal Git diff reviewer (Go 1.24 + Bubble Tea) that shows super-mezzanine phase walkthrough notes beside each changed file, shells out to an AI CLI (default provider: `opencode`, see drift note below) to draft commit messages and PR descriptions, can stage/commit/push and open a GitHub PR, and can browse/review open GitHub pull requests (approve/request-changes/merge/close+delete-branch) via the `gh` CLI. The AI agent is always read-only; **all git and `gh` mutations happen in Go code**, never in the agent process.

## Build, test, verify

Run in this order (matches `.github/workflows/ci.yml`):

```bash
go test ./... -count=1
go vet ./...
go build ./...
git diff --check
```

- No `golangci-lint`, `Makefile`, or `gofmt`/`goimports` check exists anywhere in the repo or CI — don't assume one.
- No table-driven tests / no `t.Run` subtests anywhere — every case is its own `TestXxx` func, so `go test ./pkg -run TestName -v -count=1` targets one case directly.
- `go test ./integration -v -count=1` is Linux-only (`//go:build linux` + `_linux.go` suffix) and **compiles a fresh `lazydiff` binary per test** inside `newFixture` (`integration/pty_linux_test.go:58-64`) — slower than unit tests. It drives the real binary through a PTY (`creack/pty`) against a scratch git repo, faking `delta` and the agent as throwaway shell scripts.
- A compiled binary `lazydiff` is committed at repo root (tracked, not gitignored). Rebuilding it locally (`go build -o lazydiff ./cmd/lazydiff`, per README) dirties the working tree — don't commit that rebuild unless intentional.
- `scripts/build-all.sh <version>` cross-compiles linux/darwin(amd64+arm64)/windows with `-ldflags -X .../version.Current=<version>`; only called from `.github/workflows/release.yml` on `v*` tags. `scripts/build-all_test.sh` smoke-tests it but isn't wired into any CI workflow — run manually if you touch `build-all.sh`.
- Commit messages follow Conventional Commits (`feat(scope): ...`, `fix(scope): ...`, `test(scope): ...`, `docs(scope): ...`) — see `git log`.

## Architecture

Dependency direction (leaf → root): `diff` → `git` → `pr` → `ui`; `agent`, `config`, `delta`, `phase`, `prompt`, `version` are independent leaves also consumed by `ui`; `cmd/lazydiff` wires everything and is the only `main` package. `pr` depends on `git` (reuses `git.CommandRunner`/`git.ExecRunner` to shell out to `gh`) — one-way, no cycle.

| Package | Responsibility |
|---|---|
| `diff` | Pure unified-diff parser/model (`File`, `Hunk`) plus `BuildPatch` (slices a sub-patch from selected hunks for partial staging, git-add-p style). No git CLI calls. |
| `git` | The **only** package that shells out to `git`. `Repository` (via `git.Open`) exposes reads (`Snapshot`, `SnapshotBranch(branch, base)`, `WorktreeSnapshot(path, base)`, `WorktreeBranch`, `CurrentBranch`, `DefaultBranch`, `RemoteURL`; an empty `base` means the default branch, a named one falls back to `origin/<base>` when missing locally) and mutations (`StageFile`, `StagePatch`, `Commit`, `Push`), all routed through the `CommandRunner` interface (`ExecRunner` is the real, exported impl; the interface is the seam faked in tests). `Snapshot`/`SnapshotBranch` IDs are `sha256(mode, base, rawDiff)` hex — content-derived so the UI can tell when a refresh really changed the diff; any new snapshot-producing code (e.g. `cmd/lazydiff`'s `SnapshotPR`) must follow the same scheme, not derive an ID from metadata like a timestamp. |
| `agent` | Runs the external AI CLI via the `Runner` interface. `Generic` pipes the prompt over stdin, streams stdout/stderr line-by-line as `Event`s. `Copilot` wraps `Generic`, writing the prompt to a temp file and adding read-only/no-external-tool CLI flags. `OpenCode` wraps `Generic`, adding `--pure` (when external tools disallowed) and `--auto` (non-interactive) flags. |
| `config` | Loads/validates `$XDG_CONFIG_HOME/lazydiff/config.toml` (TOML), overlaid onto `Default()`. |
| `prompt` | Compiles the 2 prompt templates (commit_message/pr_description) from `config` into `text/template`s, renders against a `Context`. Configs that still set the removed `overall`/`detail` prompts load fine: go-toml ignores unknown keys. |
| `phase` | Reads super-mezzanine phase walkthroughs from `~/.cache/tmp/*-phase-*-walkthrough.json` (written by `phase-walkthrough` in `~/Proj/super-mezzanine`, which enforces the `<worktree>-phase-<N>-walkthrough.json` name). `Finder.Find(branch)` returns the newest one whose `head` is that branch; it re-parses a file only when its size or mtime changes, since it runs on every 2 s refresh. |
| `delta` | Shells out to `delta` for ANSI-colored diff display; falls back to raw diff text on any failure (missing binary, non-zero exit). Display-only — raw diff is always what's parsed and sent to the agent. |
| `pr` | Two independent responsibilities. (1) Ticket-ID extraction + GitHub-only compare-URL construction + opening it in the browser — "PR creation" is push + a pre-filled `github.com/.../compare/...` URL (lazygit-style); non-`github.com` remotes error out by design. Default ticket pattern extracts a bare 6-10 char lowercase-alphanumeric ID from the branch name (ClickUp-style) and prefixes it `CU-` only in generated titles/trailers. (2) `GitHub` (`pr/gh.go`) — a `gh` CLI wrapper for PR *review*: `ListPRs`/`PR`/`PRDiff`/`Approve`/`RequestChanges`/`Merge`/`Close`/`DeleteBranch`, all via `git.CommandRunner` (not `git.Repository`) and all gated by `requireGitHub()` (github.com-only, checked per call). |
| `version` | `Current` var (default `"dev"`, overridden via `-ldflags` on tagged builds) plus self-update (`CheckForUpdate`/`PerformUpdate`) — shells out to `gh` independently of `pr.GitHub` (distinct code path, same CLI). |
| `ui` | The Bubble Tea app: `Model` (state), `TreeModel` (file/hunk tree + staging checkboxes), `BranchSelector`/`PRSelector` (list + cursor, mirror each other), `ActionDialog` (shared commit/PR-description/request-changes modal, editable textarea) and `ConfirmDialog` (title+hint modal, no editable text, for approve/merge/close+delete), the phase notes pane (`ui/notes.go`), layout/rendering. |
| `cmd/lazydiff` | `main` — loads config, opens the repo, picks the agent adapter from `cfg.Agent.Provider`, constructs `pr.GitHub` from the `origin` remote URL and a `phase.Finder` on `~/.cache/tmp`, wires everything into `ui.Model` (including `repositoryLoader.SnapshotPR`, which builds a PR's `git.Snapshot` from `gh pr view`+`gh pr diff`), runs the Bubble Tea program. |

### UI async pattern

Every git/agent operation is a `tea.Cmd` (closure over value-copied deps, never `*Model`) returning a typed `*Msg` handled in `Model.Update` (`ui/model.go`).

`SnapshotLoader` (reads) and `Mutator` (stage/commit/push/branch/remote) are the interfaces `ui.Model` depends on instead of `git.Repository` directly — `Repository` satisfies both implicitly (structural typing, no `var _ Mutator = ...`). This is the seam that lets `ui` tests run with zero real git process.

### Phase notes pane (pane 3)

Replaced the old per-file AI explainer (removed with its `a`/`x` keys and `overall`/`detail` prompts). `refreshCmd` looks up the walkthrough for the branch on screen inside the refresh closure — `TreeModeBranchDiff` (selected branch), `TreeModeWorktreeDiff` (`git.WorktreeBranch`, asked each refresh because a worktree moves on to the next phase's branch), `TreeModePRDiff` (`HeadRefName`) — and returns it on `snapshotMsg.Phase`/`prDiffLoadedMsg.Phase`; `Model.phase` is replaced by every such message, so other modes clear it. When a walkthrough exists, the branch is diffed against its `Base` (the ticket branch) unless `againstMain` is set; `b` flips `againstMain` (branch/worktree views only). The pane lists `TreeModel.Files()` (tree order, collapsed folders included); `notesStart` keeps the header in view while the selected file's entry fits on the first screen and otherwise pins that entry to the top. `notesScroll` is an offset from that automatic position for `j`/`k`/`g`/`G` in the focused pane, reset to 0 whenever the tree cursor moves.

### Commit/PR mutation flow (confirm-before-mutate)

`c` (commit — only when `mode == git.WorkingTree` and the staging plan is non-empty) and `o` (PR — always available, except in `TreeModePRDiff` where `o` opens the reviewed PR's URL instead, see below) open `ActionDialog` immediately in a "generating" state, stage/diff/render a prompt, and stream the agent's draft into an editable `bubbles/textarea`. **Nothing mutates the repo (stage, commit, push, or open a browser URL) until the user presses `ctrl+s` inside the open dialog**; `esc` cancels, `ctrl+r` restarts generation from scratch. Confirm handlers additionally no-op unless `dialog.Ready && dialog.Err == nil`.

### PR review flow (browse, diff, approve/merge/close)

`[`/`]` cycles `TreeModeWorktree → TreeModeBranchSelector → TreeModePRSelector` (and back); `enter`/`l` on a `PRSelector` row loads that PR's diff (`TreeModePRDiff`) via `SnapshotLoader.SnapshotPR`, caching the result in `PRSelector.diffCache` keyed by PR number; `h` steps back one level (PR diff → PR selector → branch selector). Only in `TreeModePRDiff`, a `g`-prefixed two-key sequence (`ga`/`gr`/`gm`/`gd` — approve/request-changes/merge/close+delete-branch) is read via a `pendingPRKey` field that is unconditionally cleared at the top of every `updateKey` call and re-armed only by `g` itself — this is what stops a stale `g` press from misfiring on an unrelated later keystroke. `ga`/`gm`/`gd` open a `ConfirmDialog` (no editable text); `gr` opens an `ActionDialog` (kind `RequestChangesDialog`, hand-written comment, no AI regeneration). **All four stay open until the async `prActionDoneMsg` result arrives** (mirroring the commit/PR-description dialogs above) — `ActionConfirm` does not close the dialog synchronously; the dialog is only cleared on success, with `Err` attached and left open on failure, so a failed mutation is never silently invisible. Closing a PR treats branch deletion as best-effort: if `Close` succeeds but `DeleteBranch` fails, the dialog still closes (the primary action succeeded) but the status line surfaces the delete failure explicitly rather than swallowing it.

### Staging → git mapping

`TreeModel` checkboxes are tri-state (`Unchecked`/`Checked`/`Indeterminate`), keyed by stable `diff.File.ID`/`diff.Hunk.ID` (survives tree rebuilds on refresh). `TreeModel.StagingPlan()` turns checked state into one `StageAction` per touched file: fully-checked file → `Mutator.StageFile`; partially-checked (some hunks) → `diff.BuildPatch` + `Mutator.StagePatch`. Checkboxes only render/apply in `git.WorkingTree` mode.

## Testing conventions

- **Fakes, not mocks** — hand-written structs implementing the real interfaces (`fakeRunner` for `git.CommandRunner`; `fakeLoader`/`fakeRenderer`/`fakeMutator`/`fakeOpener` for `ui`'s interfaces). `agent.Runner` and `delta.Renderer` are tested against literal throwaway shell-script "binaries" written to `t.TempDir()` instead — no real `copilot`/`delta`/network needed outside `integration/`.
- No golden files, no `testdata/` directories.
- **`fakeLoader` gotcha** (`ui/model_test.go:215-226`): `Snapshot()` returns `snapshots[index]` and only advances `index` if not already at the last element (repeats the final snapshot forever instead of panicking on overrun). When a test calls a `tea.Cmd` directly (e.g. `model.startCommitCmd()()`, bypassing `Init`), seed **exactly** the one snapshot that call will consume, at index 0 — extra "just in case" entries silently change which snapshot content the assertion sees. Documented inline at `ui/model_test.go:388-392`, `:549-552`, `:636-638`.
- `ui/view_test.go`'s `TestBoxWithDeltaContent` is a `Printf`-based debug harness with no real assertions — it always passes; don't copy its style.

## Documentation drift (trust code over README here)

- README's example config shows `provider = "copilot"` as the default; the actual compiled-in default (`config.Default()`, `config/config.go:80-97`) is `provider = "opencode"`, `command = "opencode"`, `args = ["run"]`.
- README's "Controls" table is stale versus `ui/render.go`'s `helpText()`/`statusLine()` and the real `updateKey` switch in `ui/model.go`: `space` toggles a staging checkbox (expand/collapse is `h`/`l`), `c` starts the commit flow, and `ctrl+a` (check-all) / `o` (PR) are missing from the README table entirely.

## Design docs

`docs/superpowers/specs/*.md` and `docs/superpowers/plans/*.md` hold the original feature specs and implementation plans (UI design, CI/release design, pane layout, stage-commit-PR design) — check these for the "why" behind a package boundary or UI decision before re-deriving it.
