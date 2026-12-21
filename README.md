# lazydiff

`lazydiff` is a terminal Git diff reviewer. When you review a super-mezzanine phase branch, it shows the phase walkthrough's note for each changed file next to the diff. It uses an AI agent to draft commit messages and pull request descriptions.

## Features

- Go + Bubble Tea terminal UI.
- Changed-file tree with expandable hunks.
- Delta-rendered diff output with raw-diff fallback.
- Working-tree, staged, and branch-vs-default diff modes.
- Phase notes pane: each changed file's note from the phase walkthrough, kept on the file under the tree cursor.
- Phase branches diffed against their ticket branch, with a key to switch to the default branch.
- Default GitHub Copilot CLI adapter with read-only repository inspection.
- Generic agent command support through stdin.
- Responsive 28/72 tree-to-review composition for narrow terminals.

## Requirements

- Go 1.24.2 or newer.
- Git repository.
- Delta optional. Without Delta, raw Git diff remains available.
- Copilot CLI optional when using `provider = "generic"`; required for default configuration.

## Build and Run

```bash
go build -o lazydiff ./cmd/lazydiff
./lazydiff --version
./lazydiff
```

Local builds report `lazydiff dev`. Release binaries report their `vX.Y.Z` tag.

Run from repository root. Use custom TOML configuration with:

```bash
./lazydiff -config /path/to/config.toml
```

## Configuration

Default path is `$XDG_CONFIG_HOME/lazydiff/config.toml`, or `$HOME/.config/lazydiff/config.toml` when `XDG_CONFIG_HOME` is unset.

Default configuration uses Copilot:

```toml
[agent]
provider = "copilot"
command = "copilot"
args = []
read_only = true
allow_external_tools = false
```

`[agent.prompts]` can replace the built-in `commit_message` and `pr_description` prompts. Custom templates replace those defaults and do not receive future prompt updates automatically. Templates support `{{repository}}`, `{{mode}}`, `{{staged_diff}}`, `{{branch_diff}}`, `{{ticket}}`, `{{branch}}` and `{{base_branch}}`; the commit message prompt must include `{{staged_diff}}` and the pull request prompt `{{branch_diff}}`. Older configs that still set `overall` or `detail` load as before; those prompts are ignored.

Generic commands receive the rendered prompt through stdin:

```toml
[agent]
provider = "generic"
command = "/home/user/bin/review-agent"
args = ["--markdown"]
```

Commands execute directly without shell parsing. Copilot requests use a restrictive temporary prompt file to avoid command-line length limits. Read-only mode excludes file writes and shell tools; external tools and MCP servers are disabled by default.

## Controls

```text
Tab / Shift+Tab  move focus
Up / Down        navigate focused pane
Space            expand/collapse file
1 / 2 / 3        focus files / diff / phase notes pane
[ / ]            cycle left pane when focused
b                diff a phase branch against its ticket branch or the default branch
m                cycle diff mode
r                refresh Git snapshot
g / G            top / bottom
?                help
q                quit
```

## Phase Notes

When a super-mezzanine phase closes, its walkthrough is saved as `~/.cache/tmp/<worktree>-phase-<N>-walkthrough.json`: the phase title and summary, the phase branch (`head`), the ticket branch it merges into (`base`), and one note per changed file. When you open a branch in the branch, worktree or PR view, lazydiff looks for the walkthrough whose `head` is that branch and shows its notes in pane 3: every changed file in tree order, with the file under the tree cursor highlighted and scrolled into view. Files without a note say so.

A branch with a walkthrough is diffed against its ticket branch, so the file list matches the notes. `b` switches the branch and worktree views to the default branch and back; a PR keeps the base GitHub gives it. Walkthroughs are read again on each refresh, so a rewritten walkthrough shows up without restarting.

## Delta Presentation

Raw Git output is canonical for parsing and agent prompts. Display output is piped directly to:

```text
delta --paging=never --color-only --width=<available width>
```

Delta inherits Git configuration, including syntax themes, line numbers, side-by-side settings, and colors. If Delta is unavailable or fails, `lazydiff` displays raw diff and reports fallback status.

## Installation

### Prerequisites

- [git](https://git-scm.com) — Git repository operations
- [GitHub CLI](https://cli.github.com) (`gh`) — release downloads and authentication

### Linux

```bash
mkdir -p ~/.local/bin
gh release download --repo alex-irvine/lazydiff --pattern 'lazydiff-linux-amd64' --output ~/.local/bin/lazydiff --clobber
chmod +x ~/.local/bin/lazydiff
```

### macOS

```bash
mkdir -p ~/.local/bin
gh release download --repo alex-irvine/lazydiff --pattern 'lazydiff-darwin-arm64' --output ~/.local/bin/lazydiff --clobber
chmod +x ~/.local/bin/lazydiff
```

Use `lazydiff-darwin-amd64` for Intel Macs.

### Windows (PowerShell)

```powershell
New-Item -ItemType Directory -Force -Path "$HOME\.local\bin" | Out-Null
gh release download --repo alex-irvine/lazydiff --pattern "lazydiff-windows-amd64.exe" --output "$HOME\.local\bin\lazydiff.exe" --clobber
```

### Updating

Re-run the same install command for your OS. The `--clobber` flag overwrites the existing binary.

## Release Requirements

- Git is required.
- Delta is optional; raw diff is used when Delta is unavailable.
- Copilot CLI is required only for default `provider = "copilot"`.
- `provider = "generic"` supports configured local agents through stdin.
- Configuration path is `$XDG_CONFIG_HOME/lazydiff/config.toml` or `$HOME/.config/lazydiff/config.toml`.

## Verification

```bash
go test ./... -count=1
go vet ./...
go build ./...
git diff --check
```

Linux PTY integration tests use temporary repositories and fake Delta/agent commands:

```bash
go test ./integration -v -count=1
```

Visual reference: [`docs/lazydiff-visual.html`](docs/lazydiff-visual.html). Product design: [`docs/superpowers/specs/2026-07-17-lazydiff-design.md`](docs/superpowers/specs/2026-07-17-lazydiff-design.md). CI/release design: [`docs/superpowers/specs/2026-07-17-lazydiff-ci-release-design.md`](docs/superpowers/specs/2026-07-17-lazydiff-ci-release-design.md).
