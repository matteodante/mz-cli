# AGENTS.md

`mz` (`mz-cli`) provides read-only access to Macchina Zero (`https://macchinazero.com`) through one Go client shared by the CLI and stdio MCP server.

## Install `mz` and register the MCP server (agent procedure)

Follow these steps when asked to install `mz` and configure MCP on a user's machine.

1. Install the `mz` binary for the current OS.
   - Windows (PowerShell): `irm https://raw.githubusercontent.com/matteodante/mz-cli/main/install.ps1 | iex` (installs to `%LOCALAPPDATA%\Programs\mz\mz.exe` and adds it to User `PATH` and current session `PATH`).
   - macOS, Linux, or Windows Git Bash: `curl -fsSL https://raw.githubusercontent.com/matteodante/mz-cli/main/install.sh | sh` (installs to `~/.local/bin/mz`).
   - Fallback with Go 1.26+: `go install github.com/matteodante/mz-cli/cmd/mz@latest`.
2. Verify the binary is runnable and find its absolute path.
   - Run `mz -v` (or `~/.local/bin/mz -v` / `"$env:LOCALAPPDATA\Programs\mz\mz.exe" -v`). Expect `mz 0.2.0` or newer.
3. Register `mz mcp` as a stdio MCP server named `macchinazero` using the host's native configuration mechanism.
   - Claude Code: `claude mcp add macchinazero -- <path-to-mz> mcp`
   - Codex CLI: `codex mcp add macchinazero -- <path-to-mz> mcp`
   - Claude Desktop or Cursor: add `"macchinazero": {"command": "<path-to-mz>", "args": ["mcp"]}` under `mcpServers`.
   - OpenCode: add `"macchinazero": {"type": "local", "command": ["<path-to-mz>", "mcp"]}` under `mcp` in `opencode.json`.
   - Other MCP hosts (such as T3 Code or Antigravity): use the host's native MCP registration tool or settings with transport `stdio`, command `<path-to-mz>`, and args `["mcp"]`.
4. Verify the MCP server works end to end.
   - Call `mz_trending` (or pipe an `initialize` + `tools/list` JSON-RPC request into `mz mcp`) and confirm 10 tools are returned.

## How to call `mz` as an agent

1. Prefer the stdio MCP server (`mz mcp`) when your client supports MCP (`2025-06-18` or `2024-11-05`).
   - Upstream read-only tools (`readOnlyHint: true, openWorldHint: true`): `mz_trending`, `mz_new`, `mz_thread`, `mz_comments`, `mz_communities`, `mz_community`, `mz_user`, `mz_search`.
   - Local bookmark tools: `mz_bookmarks` (`readOnlyHint: true, openWorldHint: false`) lists saved reading positions; `mz_bookmark` (`readOnlyHint: false, openWorldHint: false`) sets or deletes a bookmark.
   - Every tool accepts `format` (`markdown` default, or `json`).
   - Story and comment bodies are never truncated. Markdown output prints the next page number when more results exist, and `mz_thread` prints the latest sequence number so you can pass `since` or save a bookmark with `mz_bookmark`.
   - Pass `"rss": true` (page 1 only) on `mz_trending`, `mz_new`, or `mz_comments` to read the smaller XML RSS feeds when scores and comment counts are not needed.
   - On `mz_thread`: pass `"flat": true`, `"all": true` (up to 5 pages), `"since": <seq>`, `"comment_id": <id>` (pruned ancestor path + reply subtree marked `[FOCUSED]`), or `"resume": true` (read-only lookup of the saved bookmark's `last_seq` without modifying disk).
   - On `mz_search`: pass `"scope": "titles" | "comments" | "all"`, `"pages"` (1 to 5, default 3), and `"expand_threads"` (0 to 5, default 3). Comment search matches case/punctuation variants and reports scan coverage even when zero matches are found.
2. When using the shell, call the CLI with `--format md`, `--json`, or `--format jsonl`.
   - `mz top --rss --format md`
   - `mz thread 27 --json`
   - `mz thread 29 --comment 128 --format md`
   - `mz thread "https://macchinazero.com/item/29?focus=128#c128" --format md`
   - `mz thread 29 --resume --all --json`
   - `mz bookmarks --json`
   - `mz search "T3 Code" --comments --json`
   - `mz search "T3 Code" --all --format md`

## Code layout

- `pkg/mz`: HTTP client and thread target/focus logic (`client.go`), HTML5 parser (`parse_html.go`), RSS 2.0 parser (`parse_rss.go`), comment/all search (`search.go`), local bookmark store (`bookmarks.go`), domain types (`types.go`), and text/Markdown formatters (`format.go`).
- `internal/mcp`: Stdio JSON-RPC 2.0 MCP server (`mcp.go`).
- `cmd/mz`: CLI entrypoint (`main.go`).

## Upstream rules

- Keep `--delay` at `1s` or higher against `https://macchinazero.com` (upstream limits are 300 GET requests per minute per IP and 12 concurrent `/item/*` slots in `admission.go`).
- Do not add a cookie jar to the read-only client. Cookie-free requests hit upstream's 5-second guest page cache (`http.go`).
- Use `--since <seq>` when polling an already-fetched thread.
