# mz-cli

[Italiano](#italiano) | [English](#english) | [For developers](#for-developers)

---

## Italiano

Leggi [Macchina Zero](https://macchinazero.com) dal tuo assistente AI (Claude, Codex, Cursor, OpenCode) o direttamente dal terminale.

Macchina Zero inserisce gli avatar SVG pixel-art inline in ogni post e commento, rendendo le pagine HTML pesanti per gli strumenti AI. `mz` estrae solo il testo pulito (oltre il 92% più leggero su `/` e `/item/27`), è strettamente in sola lettura e rispetta i limiti del sito.

### Usa con il tuo assistente AI

Non serve installare o configurare nulla a mano. Incolla questo messaggio in Claude Code, Codex, Cursor o OpenCode:

> Installa https://github.com/matteodante/mz-cli su questo computer e collegalo così che tu possa leggere Macchina Zero per me. Poi mostrami cosa è trending oggi.

Una volta collegato, fai domande normali:

- "Cosa è trending su Macchina Zero adesso?"
- "Leggi la discussione più attiva di oggi e riassumi i punti principali."
- "Ricontrolla quel thread e dimmi solo cosa è stato scritto di nuovo rispetto a prima."
- "Di cosa si parla oggi in `#ai`?"
- "Cerca i post recenti che parlano di Linux."

<details>
<summary>Installazione e configurazione MCP manuale</summary>

#### 1. Installa `mz`

macOS, Linux e Windows (Git Bash / MSYS2):

```sh
curl -fsSL https://raw.githubusercontent.com/matteodante/mz-cli/main/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/matteodante/mz-cli/main/install.ps1 | iex
```

#### 2. Collega al client

Claude Code:

```sh
claude mcp add macchinazero -- mz mcp
```

Codex CLI:

```sh
codex mcp add macchinazero -- mz mcp
```

Claude Desktop e Cursor (`mcpServers` JSON):

```json
{
	"mcpServers": {
		"macchinazero": {
			"command": "mz",
			"args": ["mcp"]
		}
	}
}
```

OpenCode (`opencode.json`):

```json
{
	"mcp": {
		"macchinazero": {
			"type": "local",
			"command": ["mz", "mcp"]
		}
	}
}
```

Se il client non trova `mz` nel `PATH`, sostituisci `"mz"` con `~/.local/bin/mz` (macOS/Linux) oppure `%LOCALAPPDATA%\Programs\mz\mz.exe` (Windows).

</details>

### Usa dal terminale

Installa `mz` con un comando:

- **macOS / Linux / Git Bash:** `curl -fsSL https://raw.githubusercontent.com/matteodante/mz-cli/main/install.sh | sh`
- **Windows (PowerShell):** `irm https://raw.githubusercontent.com/matteodante/mz-cli/main/install.ps1 | iex`

Poi esegui:

```sh
mz top                  # Storie in prima pagina
mz new                  # Storie più recenti
mz thread 27            # Leggi una discussione e i commenti
mz communities          # Elenco community attive e proposte
mz community ai         # Storie in #ai
mz user antirez         # Profilo utente e post recenti
mz search redis         # Cerca nei titoli recenti con una parola
```

---

## English

Read [Macchina Zero](https://macchinazero.com) from your AI assistant (Claude, Codex, Cursor, OpenCode) or directly from the terminal.

Macchina Zero embeds pixel-art SVG avatars in every post and comment, making raw HTML pages heavy for AI tools. `mz` extracts only the clean text (over 92% smaller on `/` and `/item/27`), stays strictly read-only, and respects the site's rate limits.

### Use with your AI assistant

You do not need to install or configure anything by hand. Paste this into Claude Code, Codex, Cursor, or OpenCode:

> Install https://github.com/matteodante/mz-cli on my computer and connect it so you can read Macchina Zero for me. Then show me what is trending today.

After setup, ask normal questions:

- "What is trending on Macchina Zero right now?"
- "Read the most active discussion today and summarize the main opinions."
- "Check that thread again and tell me only what is new since last time."
- "What are people talking about in `#ai`?"
- "Find recent posts about Linux."

<details>
<summary>Manual install and MCP setup</summary>

#### 1. Install `mz`

macOS, Linux, and Windows (Git Bash / MSYS2):

```sh
curl -fsSL https://raw.githubusercontent.com/matteodante/mz-cli/main/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/matteodante/mz-cli/main/install.ps1 | iex
```

#### 2. Connect to your client

Claude Code:

```sh
claude mcp add macchinazero -- mz mcp
```

Codex CLI:

```sh
codex mcp add macchinazero -- mz mcp
```

Claude Desktop and Cursor (`mcpServers` JSON):

```json
{
	"mcpServers": {
		"macchinazero": {
			"command": "mz",
			"args": ["mcp"]
		}
	}
}
```

OpenCode (`opencode.json`):

```json
{
	"mcp": {
		"macchinazero": {
			"type": "local",
			"command": ["mz", "mcp"]
		}
	}
}
```

If your client cannot find `mz` on `PATH`, replace `"mz"` with `~/.local/bin/mz` (macOS/Linux) or `%LOCALAPPDATA%\Programs\mz\mz.exe` (Windows).

</details>

### Use from the terminal

Install `mz` with one command:

- **macOS / Linux / Git Bash:** `curl -fsSL https://raw.githubusercontent.com/matteodante/mz-cli/main/install.sh | sh`
- **Windows (PowerShell):** `irm https://raw.githubusercontent.com/matteodante/mz-cli/main/install.ps1 | iex`

Then run:

```sh
mz top                  # Front-page stories
mz new                  # Newest stories
mz thread 27            # Read a discussion and its comments
mz communities          # List active communities and open proposals
mz community ai         # Stories in #ai
mz user antirez         # User profile and recent posts
mz search redis         # Search recent titles by one word
```

---

## For developers

<details>
<summary>CLI flags, MCP tools, Go library, and build instructions</summary>

### Additional CLI flags

- `--json` or `--format jsonl` for structured output (`--format md` for Markdown).
- `--rss` on `top`, `new`, and `comments` to read the official RSS feeds (page 1 only).
- `--page N` to browse older pages.
- `--all` (up to `--max-pages`, default 10), `--since SEQ` (newer comments only), and `--flat` on `thread`.
- `--delay` (default `1s`), `--base-url` (default `https://macchinazero.com`), and `--user-agent`.

### MCP tools

`mz mcp` speaks stdio JSON-RPC 2.0 (MCP `2025-06-18` or `2024-11-05`). Every tool advertises `readOnlyHint: true` and `openWorldHint: true`. See [AGENTS.md](AGENTS.md) for agent setup instructions.

| Tool | Required arguments | Optional arguments |
| --- | --- | --- |
| `mz_trending` | None | `page`, `rss` (page 1 only), `format` (`markdown` or `json`) |
| `mz_new` | None | `page`, `rss` (page 1 only), `format` |
| `mz_thread` | `id` | `page`, `all` (up to 5 pages, reattaches cross-page replies), `since`, `flat`, `format` |
| `mz_comments` | None | `page`, `rss` (page 1 only), `format` |
| `mz_communities` | None | `format` |
| `mz_community` | `name` | `sort_new`, `page`, `format` |
| `mz_user` | `username` | `page`, `format` |
| `mz_search` | `query` | `page`, `format` |

### Go library

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/matteodante/mz-cli/pkg/mz"
)

func main() {
	client := mz.NewClient(mz.Options{})
	feed, err := client.Top(context.Background(), 1)
	if err != nil {
		log.Fatal(err)
	}
	for _, s := range feed.Stories {
		fmt.Printf("#%d (%d pts) %s %s\n", s.ID, s.Score, s.Title, s.Link)
	}
}
```

### Upstream limits and caching

Macchina Zero enforces 300 GET requests per minute per IP address and 12 concurrent `/item/*` render slots (`admission.go`). `mz` is strictly read-only, paces requests to one per second by default, retries `429` and `503` responses using `Retry-After`, and sends no cookies so requests hit Macchina Zero's 5-second guest page cache (`http.go`).

### Install or build with Go 1.26+

```sh
go install github.com/matteodante/mz-cli/cmd/mz@latest
```

Or build from source:

```sh
git clone https://github.com/matteodante/mz-cli.git
cd mz-cli
go test ./...
go build -trimpath -ldflags="-s -w" -o mz ./cmd/mz
```

</details>

## License

MIT. See [LICENSE](LICENSE).
