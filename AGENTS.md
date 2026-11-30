# AGENTS.md

Notes for humans and AI agents working on this fork of superfile (a Go TUI file manager).

## Key mapping strategy

Every new or changed hotkey must follow these rules.

1. Actions that **create or modify anything in the file system without asking for confirmation** use
   `Ctrl+key` or `Shift+key`. Prefer **Ctrl for creating** (new file, symlink, archive, extracted files,
   paste, thumbnails, checksums) and **Shift for modifying** (rename, move, change case).
2. Actions that create or modify **only after a confirmation or a name prompt**, or through an **external
   editor**, may use a plain key (or an F-key). Examples: `f2` rename, `f5`/`f6` copy and move, `f7` new
   directory, `e` and `f4` (editors).
3. Every other plain key (and F-key, `backspace`, ...) must **never create or modify anything**. It may
   navigate, view, select, toggle or open dialogs.
4. The key is the **first letter of the first word of the action**, or of one of the remaining words
   (`a` selects **A**ll, `b` opens **B**ookmarks, `d` opens **D**ocker). Punctuation is acceptable for
   toggles and navigation (`.`, `,`, `/`, `?`, `~`, `=`).
5. Actions that are used **more often** get the better keys. Rarely used actions should not take a good
   letter away from a frequent one.
6. Ctrl and Shift keys are also fine for actions that neither create nor modify anything.
7. Actions that **delete** must use Ctrl or Shift (Ctrl preferred), even when they ask for confirmation.

When a key cannot be assigned without breaking a rule, say so in the pull request or commit message and in
the table below, do not hide the exception.

### Known exceptions to be aware of

The defaults in `src/superfile_config/hotkeys.toml` were inherited from upstream and are not fully
consistent with the rules. When touching an action, move it towards the rules.
Both keymaps (`hotkeys.toml` and `vimHotkeys.toml`) must be kept in line with each other.

Deviations found in the default keymap:

| Rule | Key | Action | Problem |
| ---- | --- | ------ | ------- |
| 1 | `ctrl+r` | rename | modifies, Shift is preferred (`R` is the rename dialog with preview) |
| 7 | `delete` | delete | plain key, Ctrl or Shift is required (`ctrl+d` and `D` are fine) |
| 4 | `g` | verify file | not a letter of "verify" (`v` is view) |
| 4 | `S` | connect to remote | not a letter of "remote" (`r` is refresh) |
| 4 | `N` | split panel | not a letter of "split" |
| 4 | `ctrl+z` | compress | not a letter of "compress" |
| 4 | `,`, `\` | toggle suffixes, choose column | not mnemonic |
| 5 | `g`, `d`, `S` | verify, docker, remote | rarely used actions on good letters |

## Wiring a new hotkey

1. Add the field to `Hotkeys` in `src/internal/common/config_type.go` (with its `toml` tag).
2. Add the default to `src/superfile_config/hotkeys.toml` and `vimHotkeys.toml`.
3. Handle it in `mainKey` in `src/internal/key_function.go` (sidebar keys: `sidebarKey` in
   `handle_panel_navigation.go`; picker dialogs: `editorPickerKey`).
4. Add it to the help menu in `src/internal/ui/helpmenu/data.go` and to
   `website/src/content/docs/list/hotkey-list.mdx`.
5. Check it does not conflict with an existing key (grep both toml files).
6. Rebuild, then update the user config files so no field is missing:
   `bin/spf --fix-config-file --fix-hotkeys /tmp` (run inside tmux, it needs a TTY). The fix only adds
   missing fields. It does not change values that already exist, edit those by hand.

Hard-wired keys (not in the config) exist for the panel numbers (`src/internal/panel_number_keys.go`:
`N` goes to a panel, `Shift+N` opens a dialog to move (`m`) or copy (`c`) there, `q` or `Esc` cancels,
with `0` as the tenth panel; `Ctrl+N` is deliberately unassigned).

## Build, test, lint

- Build: `./build.sh` (CGO disabled, writes `bin/spf`, takes 1-2 minutes). Do not use `go build ./src/cmd`.
- Test: `go test ./src/...`. `TestGetMetadata` needs `exiftool` and fails without it.
- Lint: `golangci-lint run ./src/...` (`--fix` repairs formatting by golines).
- Lint quirks: package-level vars need `//nolint:gochecknoglobals`, magic numbers need `//nolint:mnd`,
  `exec.CommandContext` with variable arguments needs `//nolint:gosec`, cognitive complexity limit is 20,
  re-declared `err` is flagged by govet shadow, named returns need `//nolint:nonamedreturns`.
- Rebuild `bin/spf` after every change, the user runs it directly.

## Code layout

- `src/internal/`: the Bubble Tea model (`model.go`, `key_function.go`, `handle_*.go`).
- `src/internal/ui/`: components (`filepanel`, `filemodel`, `sidebar`, `preview`, `metadata`,
  `editorpicker`, `remotemodal`, `viewer`, `helpmenu`, `keyboardmap`, ...).
- `src/internal/remote/`: SSH (sftp), WebDAV and Docker backends behind one file system API.
- `src/internal/common/`: config types, styles, loading.
- `src/superfile_config/`: default config files embedded in the binary.
- Messages with `ApplyToModel(m *model) tea.Cmd` and a `BaseMessage` are dispatched by the
  `ModelUpdateMessage` case in `model.go`. Use `m.nextIoReqCnt()` for request ids and `m.showNotify(...)`
  for notifications.
- The `editorPicker` modal is reused for several lists, chosen by `m.pickerPurpose`.

## Remote locations

- A remote path is `/.spf-ssh/<segment>/<absolute path>`. Segments: `user@host:port` (SSH), `dav:` or
  `davs:` prefix (WebDAV), `docker:<container>` (Docker). `remote.Split(path)` parses it.
- Connections are shared per host (`remote.Connected`, `Connect`, `ConnectDAV`, `ConnectDocker`), any number
  of panels can use the same server. Passwords are never saved.
- Docker uses the docker CLI: listing with `docker exec C ls -ln --full-time`, files with `docker cp`.
- Never return a nil concrete pointer inside an interface (`os.FileInfo`). The WebDAV client returns a nil
  `*File` on errors and also without an error, which caused panics. Normalise it in `davBackend.Stat`.
- Remote data is cached (`remote_cache_seconds`), reads in the UI must not block on the network
  (`remote.peek`).

## Testing the TUI

Use tmux, for example:

```
tmux new-session -d -s T -x 160 -y 40 "bin/spf /tmp"
tmux send-keys -t T b
tmux capture-pane -pt T
tmux kill-session -t T
```

Add short sleeps between key presses. The log is `~/.local/state/superfile/superfile.log`.
Never modify or unmount the user's real disks and remote servers while testing, browse only.
`tmux capture-pane` output is UTF-8, cut it by characters (not bytes) when trimming.

## Style and preferences

- Use 4 spaces for indentation.
- Never use the em dash character, use a plain hyphen `-` in code, docs and messages.
- Comment only what needs clarification.
- Keep replies short.
- Commit only when asked. Commit messages end with the trailer
  `Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>`.
