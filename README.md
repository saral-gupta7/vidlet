<div align="center">

# vidlet

**YouTube, from your terminal.**

Paste a link, then copy any metadata field, preview and save the thumbnail,
read and search the transcript, and cut a clip, all from one keyboard- and
mouse-friendly TUI.

[Website](https://vidlet.srlgpta.xyz) · [Install](#install) · [Usage](#usage) · [Themes](#themes) · [Scripting](#scripting)

<img src="docs/screenshots/info.png" alt="vidlet info tab" width="860">

</div>

## Features

- **Metadata inspector**: title, channel, dates, stats, tags, chapters, the full description and the raw yt-dlp JSON. Every field has its own copy button.
- **Thumbnails**: every size YouTube serves, previewed right in the terminal. Kitty and Ghostty show it at full resolution; other terminals get smooth half-block rendering. Save or copy the URL in one click.
- **Transcripts**: manual and auto-generated captions in any available language. Live search with highlighted matches, timestamps on or off, export to TXT / SRT / VTT / JSON, or copy everything.
- **Clips and downloads**: cut by timestamp or by chapter and save as MP4, MP3 or M4A, at any quality, with fast (keyframe) or precise (frame-accurate) cuts. Only the range you ask for is downloaded.
- **Mouse support**: tabs, buttons, list rows and ◂ ▸ selectors are all clickable, and the wheel scrolls.
- **9 themes**: ember, tokyo-night, catppuccin, rose-pine, gruvbox, nord, dracula, matrix, mono. Each has light and dark variants, picked automatically from your terminal background.
- **Scriptable**: every feature is also a plain subcommand that writes to stdout.

<table>
<tr>
<td><img src="docs/screenshots/thumbnail.png" alt="Thumbnail tab"></td>
<td><img src="docs/screenshots/transcript-search.png" alt="Transcript search"></td>
</tr>
<tr>
<td><img src="docs/screenshots/download.png" alt="Clip download"></td>
<td><img src="docs/screenshots/themes.png" alt="Theme picker"></td>
</tr>
</table>

## Install

vidlet drives [yt-dlp](https://github.com/yt-dlp/yt-dlp) and [ffmpeg](https://ffmpeg.org), so install those first:

```sh
brew install yt-dlp ffmpeg deno     # deno is the JS runtime yt-dlp uses for YouTube
```

Then pick one:

```sh
# Go (1.26+)
go install github.com/saral-gupta7/vidlet/cmd/vidlet@latest

# Script: macOS / Linux, latest release binary into ~/.local/bin
curl -fsSL https://vidlet.srlgpta.xyz/install.sh | sh

# Or download an archive for macOS, Linux or Windows:
# https://github.com/saral-gupta7/vidlet/releases
```

Check everything is wired up with `vidlet doctor`.

## Usage

```sh
vidlet                                  # open the app
vidlet https://youtu.be/dQw4w9WgXcQ     # jump straight to a video
```

| Key | Action |
| --- | --- |
| `1`–`4`, `tab` / click | switch tabs: Info, Thumbnail, Transcript, Download |
| `↑` `↓` / wheel | move, scroll |
| `enter`, `c` | copy the selected metadata field (Info) · save (Thumbnail) · start (Download) |
| `/`, `n` / `N` | search the transcript, jump between matches |
| `←` `→` | change caption language, or a Download option |
| `s` · `o` · `y` | save · open · copy link |
| `ctrl+t` / `T` | theme picker (live preview, saved for next time) |
| `esc` | back to the URL box |
| `q` | quit (asks first if downloads are running) |

## Themes

```sh
vidlet themes                 # list them with swatches
vidlet themes tokyo-night     # make it the default
vidlet --theme catppuccin     # just this once
```

Or press `ctrl+t` in the app. The choice is saved in `~/.config/vidlet/config.json`.

<img src="docs/screenshots/theme-tokyo-night.png" alt="tokyo-night theme" width="860">

## Scripting

```sh
vidlet info URL [--json | --save]
vidlet thumb URL [--size maxres|sd|hq|mq]
vidlet transcript URL [--lang en] [--auto] [--format txt|srt|vtt|json] [-t] [--out file|.] [--list]
vidlet clip URL --from 1:20 --to 1:45 [--format mp4|mp3|m4a] [--quality 720] [--precise]
vidlet dl URL --format mp3            # whole video (a clip with no range)
```

Timestamps accept `90`, `1:30`, `1:02:03.5` or `1m30s`. Output goes to stdout where
it makes sense (`vidlet transcript URL -f srt > subs.srt`), and progress goes to stderr.

## Configuration

| Flag | Env | Default |
| --- | --- | --- |
| `-o, --output` | `VIDLET_OUTPUT` | `~/Downloads/vidlet` |
| `--theme` | `VIDLET_THEME` | `ember` |
| `--images` | `VIDLET_IMAGES` | `auto` (kitty protocol on kitty/Ghostty, else blocks) |
| `--cookies-from-browser` | `VIDLET_COOKIES_FROM_BROWSER` | — |
| `--cookies` | `VIDLET_COOKIES` | — |
| `--yt-dlp` / `--ffmpeg` | `VIDLET_YTDLP` / `VIDLET_FFMPEG` | from `PATH` |
| — | `VIDLET_YTDLP_ARGS` | extra arguments passed to yt-dlp |

**Troubleshooting**
- *"Sign in to confirm you're not a bot"*, age-restricted or members-only videos: add `--cookies-from-browser chrome` (or firefox, safari…).
- Missing formats, slow downloads, or other extraction errors: update yt-dlp (`brew upgrade yt-dlp` or `yt-dlp -U`). YouTube changes often.
- Thumbnail preview looks garbled: force the fallback with `--images blocks`.
- Selecting text with the mouse: hold `shift` (or `option` in some terminals) while dragging, since the app captures normal mouse input.

## How it works

```
cmd/vidlet            entry point (fang + cobra)
internal/cli         subcommands; no args → TUI
internal/tui         Bubble Tea v2 app: screens, tabs, themes, mouse zones, images
internal/core        domain layer: video model, cache, thumbnails, transcripts, downloads
internal/ytdlp       yt-dlp subprocess wrapper, progress parsing, error hints
internal/transcript  json3 / WebVTT parsing (incl. rolling auto-captions) → txt/srt/vtt/json
internal/timecode    timestamp parsing and formatting
internal/youtube     URL → video ID
```

- **One metadata call per video.** `yt-dlp -J` runs once and is cached; every tab reads from it.
- **Direct fetches.** Thumbnails and captions come straight from YouTube's URLs (including the HLS caption playlists YouTube now uses for auto-captions), with yt-dlp only as a fallback.
- **Ranged downloads.** Clips use `--download-sections`, so a 20-second clip doesn't download the whole video. Capped qualities prefer H.264/AAC so files play everywhere.
- **Images done right.** On kitty and Ghostty, thumbnails are uploaded once with the kitty graphics protocol and drawn with Unicode placeholders, which keeps them in sync with Bubble Tea's cell renderer. Everywhere else they're resampled with Catmull-Rom into half blocks.

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles),
[Lip Gloss](https://github.com/charmbracelet/lipgloss), [Fang](https://github.com/charmbracelet/fang) and
[bubblezone](https://github.com/lrstanley/bubblezone).

## Development

```sh
make build             # ./bin/vidlet
make test              # unit + render tests (offline)
make test-integration  # real YouTube round-trip
make lint
./scripts/screenshots.sh   # regenerate docs/screenshots and site/shots
```

Releases are cut by pushing a `v*` tag; GoReleaser builds binaries for macOS, Linux and Windows.

## License

[MIT](LICENSE). vidlet is a personal tool: respect YouTube's Terms of Service and creators' rights.
