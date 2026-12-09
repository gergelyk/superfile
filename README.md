<div align="center">

<h4>superfile is supported by the community.</h4>

<a href="https://ko-fi.com/yorukot">
  <img alt="Donate to superfile on Ko-fi" src="https://ko-fi.com/img/githubbutton_sm.svg">
</a>

<hr>

</div>

<div align="center">
<br>
<picture>
  <source width="300" media="(prefers-color-scheme: dark)" srcset="website/src/assets/superfile-night.svg" />
  <source width="300" media="(prefers-color-scheme: light)" srcset="website/src/assets/superfile-day.svg" />
  <img alt="superfile LOGO" src="website/src/assets/superfile-day.svg" />
</picture>
<br><br>

[![License MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://raw.githubusercontent.com/yorukot/superfile/refs/heads/main/LICENSE) [![Discord Link](https://img.shields.io/discord/1338415256875307110?label=discord&logo=discord&logoColor=white)](https://discord.gg/YYtJ23Du7B) [![Release](https://img.shields.io/github/v/release/yorukot/superfile.svg?style=flat-square)](https://github.com/yorukot/superfile/releases/latest) ![Homebrew downloads](https://img.shields.io/homebrew/installs/dy/superfile?label=Homebrew) ![GitHub downloads](https://img.shields.io/github/downloads/yorukot/superfile/total?label=GitHub%20downloads%20assets%2Freleases) [![CodeRabbit Pull Request Reviews](https://img.shields.io/coderabbit/prs/github/yorukot/superfile?utm_source=oss&utm_medium=github&utm_campaign=yorukot%2Fsuperfile&labelColor=171717&color=FF570A&&label=CodeRabbit+Reviews)](https://www.coderabbit.ai/)

![](website/src/assets/demo.png)

</div>

## Demo

| Perform common operations  |
| -------------------------- |
| ![](asset/readme/demo.gif) |

## Content

- [Demo](#demo)
- [Content](#content)
- [Installation](#installation)
  - [macOS and Linux](#macos-and-linux)
  - [Windows](#windows)
    - [Powershell](#powershell)
    - [Winget](#winget)
    - [Scoop](#scoop)
  - [More installation methods](#more-installation-methods)
- [Build](#build)
  - [For macOS/Linux](#for-macoslinux)
  - [For Windows](#for-windows)
- [Start superfile](#start-superfile)
- [Supported Systems](#supported-systems)
- [Tutorial](#tutorial)
- [Plugins](#plugins)
- [Themes](#themes)
- [Features added by this fork](#features-added-by-this-fork)
- [Shell integration](#shell-integration)
- [Hotkeys](#hotkeys)
- [Notes](#notes)
- [Troubleshooting](#troubleshooting)
- [Uninstalling](#uninstalling)
  - [macOS and Linux](#macos-and-linux-1)
  - [Windows](#windows)
- [Contributing](#contributing)
- [Thanks](#thanks)
  - [Support](#support)
  - [Core maintainer](#core-maintainer)
  - [Contributors](#contributors)
  - [Powered by](#powered-by)
  - [Star History](#star-history)
- [༼ つ ◕\_◕ ༽つ Please share.](#-つ-_-つ-please-share)

## Installation

### macOS and Linux

```bash
bash -c "$(curl -sLo- https://superfile.dev/install.sh)"
```

If you want to inspect the script, see : [install.sh](./website/public/install.sh)

### Windows

#### Powershell

```powershell
powershell -ExecutionPolicy Bypass -Command "Invoke-Expression ((New-Object System.Net.WebClient).DownloadString('https://superfile.dev/install.ps1'))"
```

If you want to inspect the script, see : [install.ps1](./website/public/install.ps1)

#### [Winget](https://winget.run/)

```powershell
winget install --id yorukot.superfile
```

#### [Scoop](https://scoop.sh/)

```
scoop install superfile
```

### More installation methods

[Click me to check on how to install](https://superfile.dev/getting-started/installation/)

## Build

You can build the source code yourself by using these steps:

**Requirements**

- [golang](https://go.dev/doc/install)

**Build Steps**

Clone this repository using the following command:

```
git clone https://github.com/yorukot/superfile.git --depth=1
```

Enter the downloaded directory:

```bash
cd superfile
```

### For macOS/Linux

Run the `build.sh` file:

```bash
./build.sh
```

Add the binary file to your $PATH, e.g., in `/usr/local/bin`:

```bash
sudo mv ./bin/spf /usr/local/bin
```

### For Windows

```bash
go build -o bin/spf.exe
```

Edit System Environment Variables and add superfile repo's `bin` directory to your PATH

## Start superfile

```bash
spf
```

## Supported Systems

- \[x\] Linux
- \[x\] macOS
- \[x\] Windows (Not fully supported yet)

## Tutorial

After you install superfile, you can go [here](https://superfile.dev/getting-started/tutorial/) to briefly understand how to use superfile!

## Plugins

[Click me to the plugins wiki](https://superfile.dev/list/plugin-list/)

## Themes

[Click me to the theme wiki](https://superfile.dev/configure/custom-theme/)

## Features added by this fork

This fork ([gergelyk/superfile](https://github.com/gergelyk/superfile)) adds the following on top of [yorukot/superfile](https://github.com/yorukot/superfile). Hotkeys are listed in the [hotkey list](website/src/content/docs/list/hotkey-list.mdx), `F1` shows them on a keyboard map.

**Remote locations**

- SFTP (SSH), WebDAV and Docker containers browsed as normal panels, cached and non-blocking, usable in many panels at once
- Remote dialog, bookmarks pane with sections and shortcuts, remote shell commands, previews of remote files

**Archives and files**

- Browse zip, tar, tar.gz, tgz and 7z archives without unpacking: delete, rename, add, extract, create folders
- Archive dialog (zip, tar, tgz, 7z, level, password), extract, backups and restore (`name.bXY`)
- SQLite files open like folders (read-only, paged tables, foreign key links), CSV/TSV viewer
- Restore from the trash, EXIF dialog with GPS links (Google Maps, mapy.com)
- Multi-item symlinks, `.md5` checksums and `.asc` signatures with verification, `.thumbs` thumbnails
- Copy path menu (absolute, names, git-relative, `zip://`, `tgz://`, `tar://`, `7z://`, `sqlite://` schemes)

**Rename**

- Rename dialog with a live preview: change case (snake, Pascal, UPPER, kebab, flat, Natural, Pascal_Snake), numbers or a regular expression

**Panels and navigation**

- Go to panel N with `1`-`9`, `0`; `Shift+N` moves or copies the items to panel N
- New panel next to the focused one, split panel, `=` syncs the other panels
- Optional parent directory item, remembered cursor position, session restore (`-C`/`--no-cd` to skip), `-G`/`--no-glyphs` for terminals without Nerd Font
- Glob filter per panel, three-state `.gitignore` mode, more sort kinds (date created, suffix, sizes on disk), configurable property column
- File type colors, dimmed suffixes in several layouts, symlink targets, free space in the title, richer metadata (permissions, attributes, size on disk)

**Git**

- Git dialog: branches (with search), create branch, commit and amend with staging, push, pull, checkout, clean, log browser
- Status marks in file rows, branch and status in the panel, repository icon
- `g d` runs `git diff` (diffnav if available), `i` / `I` compare files with difftastic or the configured diff tool

**Viewer and terminal**

- Browser viewer for text, images, PDF (with minimap), Markdown, CSV, Excalidraw, Mermaid and draw.io, with editing, navigation and a code outline
- Local HTML server for HTML files, keyboard map (`F1`)
- Built-in terminal in the footer (`` ` ``) or maximized (`~`), for local, SSH and Docker locations, one shell per panel (see below)

**Footer, previews and misc**

- Footer panes (clipboard, metadata, processes) opened and closed with `c`, `m`, `p`
- Async thumbnails with a spinner, Kitty image preview, WebDAV text and JPEG previews
- External editor picker, all temporary files and directories removed on exit
- Hotkey rules in [AGENTS.md](AGENTS.md), missing hotkeys keep their defaults

## Shell integration

The built-in terminal runs a shell for every file panel and keeps it running while hidden. The file panel and the shell can follow each other's directory. All options are in the superfile config (`config.toml`), see the [config wiki](https://superfile.dev/configure/superfile-config/).

| Option | Default | Meaning |
| ------ | ------- | ------- |
| `terminal_shell` | `""` | Shell with arguments. Empty means `$SHELL`, or `sh`. May contain `{SPF_SHELL_DETAILS}` (see `shell_integration`) |
| `terminal_cd_shell` | `true` | Type a `cd` into the shell to follow the panel: at the start of the shell and when the terminal opens in another directory. When `false`, the shell is never changed |
| `terminal_cd_on_open` | `false` | Type a `cd` every time the terminal is opened |
| `terminal_cd_command` | `"cd {path}"` | Command typed to change the directory, `{path}` is the quoted directory. A leading space keeps it out of the history in most shells |
| `terminal_follow_on_enter` | `true` | Check the directory of the shell after every command (`Enter`), the panel follows it |
| `terminal_follow_on_timer` | `true` | Check the directory of the shell periodically, the panel follows it |
| `terminal_cwd_poll_seconds` | `1` | Period of that check, `0` turns it off |
| `shell_integration` | `false` | Link the panel and the shell through named pipes made by the shell (local shells only) |
| `shell_cd_inp` | `""` | Pipe where superfile writes the directory of the panel, one path per line |
| `shell_cd_out` | `""` | Pipe where the shell writes its directory, one path per line, the panel goes there |

Without `shell_integration`, superfile follows the shell by typing `cd` into it and by polling its working directory. With `shell_integration = true`:

1. Superfile makes a pipe `/tmp/spf-shell-details-<superfile pid>-<number>` and puts its path where `{SPF_SHELL_DETAILS}` stands in `terminal_shell`, for example `ppool --details {SPF_SHELL_DETAILS} -- xonsh -i`.
2. The shell writes one line of JSON with a `pid` field into it, ended with a newline. The pid can belong to a child of the started process. Without the placeholder, the pid of the started process is used.
3. In `shell_cd_inp` and `shell_cd_out`, `{SHELL_PID}` is replaced with that pid. A relative path is in the temporary directory. An empty value turns the pipe off.

Keys: `` ` `` toggles the terminal in the footer area, `~` toggles it maximized. Both keys also close it.

## Hotkeys

> [!WARNING] If you are vim/nvim user please change your default hotkeys config to vim version!

[**Click me to see the hotkey wiki**](https://superfile.dev/configure/custom-hotkeys/)

## Optional tools

- [difftastic](https://github.com/Wilfred/difftastic): used by `i` to compare 2 files in the terminal (`difft --display inline`). Without it, plain `diff` is used. `I` opens the configured diff tool.
- [diffnav](https://github.com/dlvhdr/diffnav): used by `g d` to show `git diff`. Without it, plain `git diff` is shown. `g D` opens the diff in the configured diff tool.

## Notes

We have an auto update functionality, that fetches superfile's latest released version from github (if last timestamp of last version check was less than 24 hours) and prints a prompt to user, if there is a newer version available.

You can turn this off, by setting `auto_check_update` to false in superfile config. [**Click me to see the config wiki**](https://superfile.dev/configure/superfile-config/)

## Troubleshooting

[**Click me to see common problem fix**](https://superfile.dev/troubleshooting/)

## Uninstalling

### macOS and Linux

```bash
bash -c "$(curl -sLo- https://superfile.dev/uninstall.sh)"
```

If you want to inspect the script, see : [uninstall.sh](./website/public/uninstall.sh)

Besides the `spf` binary in `/usr/local/bin` or `~/.local/bin`, the script also deletes your config and data folders: `~/.config/superfile`, `~/.local/share/superfile` and `~/.local/state/superfile` (or the `$XDG_*_HOME` locations if you set them, on Linux or macOS), and `~/Library/Application Support/superfile` on macOS.

### Windows

To uninstall superfile on Windows, use this powershell script.

```powershell
powershell -ExecutionPolicy Bypass -Command "Invoke-Expression ((New-Object System.Net.WebClient).DownloadString('https://superfile.dev/uninstall.ps1'))"
```

This script does not remove your config and data folder. Delete `%LOCALAPPDATA%\superfile` manually if you want it gone.

### Other install methods

If you installed superfile another way (for example with a package manager), run `spf pl` before uninstalling to see where your config and data folders are, then delete them yourself. See [config file path](https://superfile.dev/configure/config-file-path/) for all locations.

## Contributing

If you want to contribute please follow the [contribution guide](./CONTRIBUTING.md)

[**Click me to see changelog**](https://superfile.dev/changelog)

## Thanks

### Support

- a Star on my GitHub repository would be nice 🌟
- You can buy a coffee for me 💖

[![ko-fi](https://ko-fi.com/img/githubbutton_sm.svg)](https://ko-fi.com/G2G1JEGGC)

### Core maintainer

> We welcome anyone who wants to become a core maintainer. Feel free to reach out!

- **[@yorukot](https://github.com/yorukot)** - Original author and maintainer
- **[@lazysegtree](https://github.com/lazysegtree)** - Core maintainer

### Contributors

**Thanks to all the contributors for making this project even greater!**

<a href="https://github.com/yorukot/superfile/graphs/contributors">
  <img src="https://gthanks.yorukot.me/image?target=yorukot%2Fsuperfile" />
</a>

### Powered by

<a href="https://jb.gg/OpenSource"><img alt="JetBrains logo" align="right" width="200" src="https://resources.jetbrains.com/storage/products/company/brand/logos/jetbrains.svg"></a>

Thanks to JetBrains team for providing open-source licenses to support the maintenance of superfile.

### Star History

**THANKS FOR All OF YOUR STARS!** Your stars are my motivation to keep updating!

<a href="https://www.star-history.com/?repos=yorukot%2Fsuperfile&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=yorukot/superfile&type=date&theme=dark&legend=top-left&sealed_token=nEoMOYsfp1zwZ7rT-Fm6VR2yTa6cwW35VR0BwVxTuE8Dt17vRcRIQUFXeWdh6lZixlAl5e_fIVFs2Xe4cRdvAnexR5Q6JqlGVZK05Iu0mko8gYLjTdjq0g" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=yorukot/superfile&type=date&legend=top-left&sealed_token=nEoMOYsfp1zwZ7rT-Fm6VR2yTa6cwW35VR0BwVxTuE8Dt17vRcRIQUFXeWdh6lZixlAl5e_fIVFs2Xe4cRdvAnexR5Q6JqlGVZK05Iu0mko8gYLjTdjq0g" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=yorukot/superfile&type=date&legend=top-left&sealed_token=nEoMOYsfp1zwZ7rT-Fm6VR2yTa6cwW35VR0BwVxTuE8Dt17vRcRIQUFXeWdh6lZixlAl5e_fIVFs2Xe4cRdvAnexR5Q6JqlGVZK05Iu0mko8gYLjTdjq0g" />
 </picture>
</a>

<div align="center">

## ༼ つ ◕_◕ ༽つ Please share.

</div>
