# CRUDy

CRUDy is a terminal-native API client written in Go.

It is built for small terminals and keyboard-first workflows with vim-like navigation.

## What It Does

- Send `GET`, `POST`, `PUT`, `PATCH`, `DELETE` requests
- Edit query params and headers as key/value rows
- Edit request body as JSON
- Configure auth via selector: `none`, `bearer`, `basic`, `apikey`
- Save and load requests
- Save environments and inject `{{VAR_NAME}}` into URL/query/headers/body/auth
- Render response status + body in a dedicated response window

## Installation

## Prerequisites

- Go installed (recommended Go `1.22+`)
- A terminal that supports function keys (for `F5` send)

## Run Without Installing

From this project directory:

```bash
go run ./cmd/crudy
```

## Build a Binary

From this project directory:

```bash
go build -o crudy ./cmd/crudy
```

Run it:

```bash
./crudy
```

## Install to PATH (Go way)

From this project directory:

```bash
go install ./cmd/crudy
```

Then run from anywhere:

```bash
crudy
```

Note: this requires your Go bin directory in `PATH` (usually `$HOME/go/bin`).

## Optional Zsh Shortcut

If you prefer always running from source, add this to `~/.zshrc`:

```zsh
crudy() {
  (
    cd "/home/matt/Documents/Projects/api-inteface-terminal-app" || return
    go run ./cmd/crudy "$@"
  )
}
```

Reload shell:

```bash
source ~/.zshrc
```

## Storage

CRUDy stores project-local data in:

- `.apix/state.json`

That file contains saved requests and environments.

## UI Windows

- `1` Main
- `2` Query
- `3` Headers
- `4` Body
- `5` Auth
- `6` Env
- `7` Saved
- `8` Response

## Keybindings

- `h` / `l` or `[` / `]`: previous/next window
- `j` / `k`: move selection
- `i`: edit focused field
- `esc`: leave edit mode
- `F5`: send request
- `s`: save request
- `e`: save environment
- `n`: new request
- `q`: quit

Row editing (`Query` / `Headers`):

- `a`: add row
- `enter` or `i`: edit selected row
- `d`: delete selected row

Selectors:

- Main `Method`: `enter` / `h` / `l` to cycle
- Auth `Auth Type`: `enter` / `h` / `l` to cycle

## Request Data Formats

## Query and Headers

Edited as key/value rows in the UI. Internally saved as JSON object.

Example equivalent JSON:

```json
{
  "page": "1",
  "q": "cats"
}
```

```json
{
  "Accept": "application/json",
  "X-Api-Key": "{{API_KEY}}"
}
```

## Body

Body must be valid JSON.

```json
{
  "name": "example",
  "active": true
}
```

## Environments

Environment variables are line-based `KEY=value`:

```text
API_BASE=https://api.example.com
TOKEN=abc123
USER_ID=42
```

Reference variables in requests:

```text
URL: {{API_BASE}}/users/{{USER_ID}}
Authorization: Bearer {{TOKEN}}
```
