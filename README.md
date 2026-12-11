# mz-cli

[Italiano](#italiano) | [English](#english) | [For developers](#for-developers)

---

## Italiano

Leggi [Macchina Zero](https://macchinazero.com) dal tuo assistente AI (Claude, Codex, Cursor, OpenCode) o direttamente dal terminale.

### Usa con il tuo assistente AI

Non serve installare o configurare nulla a mano. Incolla questo messaggio in Claude Code, Codex, Cursor o OpenCode:

> Installa https://github.com/matteodante/mz-cli su questo computer e collegalo così che tu possa leggere Macchina Zero per me. Poi mostrami cosa è trending oggi.

Una volta collegato, fai domande normali:

- "Cosa è trending su Macchina Zero adesso?"
- "Leggi la discussione più attiva di oggi e riassumi i punti principali."
- "Salva il punto a cui siamo arrivati su quel thread, poi ricontrollalo più tardi e dimmi solo le novità."
- "Di cosa si parla oggi in `#ai`?"
- "Cerca nei titoli e nei commenti recenti chi parla di T3 Code."
- "Apri questo link a un commento e spiegami il contesto: `https://macchinazero.com/item/29?focus=128#c128`"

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
mz top                            # Storie in prima pagina
mz new                            # Storie più recenti
mz thread 27                      # Leggi una discussione e i commenti
mz thread 29 --comment 128        # Apri un commento con il suo contesto
mz thread 29 --resume             # Leggi solo le risposte nuove dall'ultima volta
mz bookmarks                      # Segnalibri locali salvati
mz communities                    # Elenco community attive e proposte
mz community ai                   # Storie in #ai
mz user antirez                   # Profilo utente e post recenti
mz search redis                   # Cerca nei titoli recenti con una parola
mz search "T3 Code" --comments    # Cerca nei commenti recenti (anche T3Code / t3-code)
mz search "T3 Code" --all         # Cerca insieme nei titoli e nei commenti
```

---

## English

Read [Macchina Zero](https://macchinazero.com) from your AI assistant (Claude, Codex, Cursor, OpenCode) or directly from the terminal.

### Use with your AI assistant

You do not need to install or configure anything by hand. Paste this into Claude Code, Codex, Cursor, or OpenCode:

> Install https://github.com/matteodante/mz-cli on my computer and connect it so you can read Macchina Zero for me. Then show me what is trending today.

After setup, ask normal questions:

- "What is trending on Macchina Zero right now?"
- "Read the most active discussion today and summarize the main opinions."
- "Bookmark where we stopped in that thread, then check later and tell me only what is new."
- "What are people talking about in `#ai`?"
- "Search recent titles and comments for mentions of T3 Code."
- "Open this comment link and explain the context: `https://macchinazero.com/item/29?focus=128#c128`"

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
mz top                            # Front-page stories
mz new                            # Newest stories
mz thread 27                      # Read a discussion and its comments
mz thread 29 --comment 128        # Focus a comment with its parent chain and replies
mz thread 29 --resume             # Read only new replies since your last visit
mz bookmarks                      # List saved local reading bookmarks
mz communities                    # List active communities and open proposals
mz community ai                   # Stories in #ai
mz user antirez                   # User profile and recent posts
mz search redis                   # Search recent titles by one word
mz search "T3 Code" --comments    # Search recent comments (matches T3Code and t3-code)
mz search "T3 Code" --all         # Search both titles and recent comments
```

---

## For developers

<details>
<summary>CLI flags, MCP tools, Go library, and build instructions</summary>

### Additional CLI flags

- `--json` or `--format jsonl` for structured output (`--format md` for Markdown).
- `--rss` on `top`, `new`, and `comments` to read the official RSS feeds (page 1 only).
- `--page N` to browse older pages.
- On `thread <id|url>`: accepts a numeric ID or direct item/comment URL (such as `https://macchinazero.com/item/29?focus=128#c128`), plus `--all` (up to `--max-pages`, default 10), `--since SEQ` (newer comments only), `--comment ID` (pruned ancestor path + reply subtree marked `[FOCUSED]`), `--resume` (reads from and updates the local bookmark; pair with `--all` when unread replies span multiple pages), and `--flat`.
- On `bookmarks`: lists saved local reading bookmarks (`--delete ID` removes one). Stored in `<UserConfigDir>/mz/bookmarks.json` (override with `MZ_BOOKMARKS_FILE`).
- On `search <query>`: `--comments` scans recent global comments with case/punctuation variant matching and expands matching threads (`--pages` 1 to 10, default 3; `--expand` 0 to 5, default 3); `--all` searches both story titles and comments.
- `--delay` (default `1s`), `--base-url` (default `https://macchinazero.com`), and `--user-agent`.

### MCP tools

`mz mcp` speaks stdio JSON-RPC 2.0 (MCP `2025-06-18` or `2024-11-05`). Upstream tools advertise `readOnlyHint: true` and `openWorldHint: true`; `mz_bookmarks` advertises `readOnlyHint: true` and `openWorldHint: false`; `mz_bookmark` advertises `readOnlyHint: false` and `openWorldHint: false`. See [AGENTS.md](AGENTS.md) for agent setup instructions.

| Tool | Required arguments | Optional arguments |
| --- | --- | --- |
| `mz_trending` | None | `page`, `rss` (page 1 only), `format` (`markdown` or `json`) |
| `mz_new` | None | `page`, `rss` (page 1 only), `format` |
| `mz_thread` | `id` | `page`, `all` (up to 5 pages, reattaches cross-page replies), `since`, `comment_id` (focused branch), `resume` (read-only bookmark lookup), `flat`, `format` |
| `mz_comments` | None | `page`, `rss` (page 1 only), `format` |
| `mz_communities` | None | `format` |
| `mz_community` | `name` | `sort_new`, `page`, `format` |
| `mz_user` | `username` | `page`, `format` |
| `mz_search` | `query` | `scope` (`titles`, `comments`, or `all`), `page`, `pages` (1 to 5), `expand_threads` (0 to 5), `format` |
| `mz_bookmarks` | None | `format` |
| `mz_bookmark` | `action` (`set` or `delete`), `id` | `last_seq`, `title`, `link`, `format` |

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
