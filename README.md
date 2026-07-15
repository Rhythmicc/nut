# NUT

NUT (**Network Utility Toolkit**) is a small, scriptable network toolbox with a
modern terminal interface. Each tool has a script-friendly command as well as
an entry in the interactive toolbox.

> NUT is an early MVP. The command and JSON schemas may change before the first
> tagged release.

## Features

- Concurrent downloads across multiple files.
- Parallel range downloads for servers that return a valid `206` response and
  `Content-Range`; automatic streaming fallback when range requests are not
  supported.
- Preallocated output files with direct offset writes for segmented downloads.
- Bubble Tea v2 dashboard with task status, total progress, speed, and errors.
- Stable line-oriented output and a machine-readable JSON mode.
- Collision-safe destination names; partial files are removed after failures.
- Local HTTP file server, bound to localhost by default.
- DNS, HTTP redirect, latency, server-header, and TLS certificate inspection.
- macOS Wi-Fi status and nearby-network discovery.

## Install

Go 1.25 or newer is required by the current Charm v2 dependencies.

```sh
go install github.com/Rhythmicc/nut/cmd/nut@latest
```

### Prebuilt binaries

Every version tag such as `v0.1.0` produces a GitHub Release with archives for
macOS (Apple Silicon and Intel), Linux (x86_64 and ARM64), and Windows x86_64.
Download the archive that matches your platform from the
[Releases page](https://github.com/Rhythmicc/nut/releases), extract it, and put
`nut` (or `nut.exe`) somewhere on your `PATH`.

For example, on an Apple Silicon Mac:

```sh
curl -LO https://github.com/Rhythmicc/nut/releases/download/vVERSION/nut_VERSION_darwin_arm64.tar.gz
tar -xzf nut_VERSION_darwin_arm64.tar.gz
install -m 755 nut /usr/local/bin/nut
```

Replace both `VERSION` values with the release number without its leading `v`.
Each release includes `checksums.txt`; verify the downloaded archive with
`shasum -a 256 -c checksums.txt` before installing it.

For local development:

```sh
go build -o nut ./cmd/nut
```

## Usage

Opening `nut` starts the toolbox home screen, powered by Bubble Tea's list,
filter, and contextual-help components. Use the arrow keys or `j`/`k` to
choose Downloads, File server, Inspect target, or Wi-Fi; press `enter` to open
the selected tool and `b`/`esc` to return home.

The download form accepts one or more pasted URLs. Press `tab` to edit the
destination directory and `enter` to start. Pasted URLs may be separated by
spaces or newlines, and `~/...` destinations are expanded to the current user's
home directory.

Explicit commands never open the full-screen toolbox. `nut get` renders one
inline Bubble progress bar in an ordinary terminal; `--plain` and `--json`
remain non-animated for logs and scripts.

```sh
nut
nut get https://example.com/archive.tar.zst
nut get --jobs 4 --connections 8 URL_A URL_B URL_C
nut get --dir ~/Downloads URL
nut serve --dir ~/Downloads --addr 127.0.0.1:8000
nut inspect https://example.com
nut wifi
```

For scripts and logs, disable terminal rendering or request JSON:

```sh
nut get --plain URL_A URL_B
nut get --json URL | jq '.tasks[] | {status, destination}'
nut --json get URL
nut --json inspect https://example.com
nut --json wifi
```

Plain output is one tab-separated final record per input URL:

```text
DONE    https://example.com/file    file    1048576 bytes
ERROR   https://example.com/missing server returned 404 Not Found
```

The process exits non-zero if any download fails. Press `q` or `ctrl-c` to
cancel and leave the TUI.

## Download safety

NUT only segments a file after the server proves range support with a valid
`206 Partial Content` response and matching `Content-Range`. Each segment is
validated again. Servers that ignore the probe are downloaded as one stream,
which prevents repeated copies of a full response from being written as
segments.

Existing destination names are not overwritten: NUT chooses `file (2).ext`,
`file (3).ext`, and so on. Work-in-progress data uses a `.nut.part` suffix.

## Other tools

`nut serve` exposes a directory with Go's HTTP file server. In the TUI, choose
the directory with a navigable file picker, then set Host and Port separately.
It listens only on `127.0.0.1:8000` by default; explicitly choose another host
when LAN access is intended.

`nut inspect` resolves a target and issues an HTTP HEAD request, reporting the
final URL, latency, response metadata, TLS version/cipher, and certificate
expiry when available.

`nut wifi` uses macOS `system_profiler` to show the active Wi-Fi interface,
current connection, and nearby networks. Connecting to a network or handling
passwords is intentionally not part of this first implementation.

Video downloading and media conversion remain outside NUT's scope.

## Development

```sh
go test ./...
go vet ./...
go build ./cmd/nut
```

## Releasing

Push an annotated version tag after the release commit is on `main`:

```sh
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
```

GitHub Actions tests the tag, cross-compiles the five supported targets, adds
SHA-256 checksums, and creates (or updates on rerun) the GitHub Release.

The main packages are:

- `internal/download`: transfer planning, range validation, concurrency, and
  progress snapshots.
- `internal/serve`: lifecycle-managed local HTTP file server.
- `internal/inspect`: DNS, HTTP, and TLS target inspection.
- `internal/wifi`: macOS Wi-Fi discovery and parsing.
- `internal/ui`: Bubble Tea v2 presentation.
- `cmd/nut`: command-line parsing and plain/JSON presentation.
