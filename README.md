# infergate-chat

A very light chat UI for an OpenAI-compatible gateway such as
[infergate-lite](https://github.com/shubhamtyagihkt/infergate-lite). One Go
binary (standard library only) serves a single HTML page.

- Streams replies token by token; thinking models' `reasoning` is shown dimmed.
- **Thinking** button turns model reasoning off (sends `reasoning_effort: "none"`)
  or back on; the **Temp** slider sets `temperature` (0–2), and **Reset** returns
  to the model's default. Both apply to the next message and are remembered by the browser.
- **System prompt** box: sent as the first message of every request in that chat
  and saved with the conversation (incognito: kept only in the page's memory).
- Remembers the conversation: every request carries the full message history.
- Saves conversations (your input and the model's output) as JSON files.
- **Incognito chats** are kept only in the page's memory and never written to any file.

## Run

```sh
make build
./bin/infergate-chat -gateway http://localhost:8080     # then open http://127.0.0.1:3000
```

Flags: `-listen` (default `127.0.0.1:3000`), `-gateway`, `-history`.

## Where history is stored

One file per conversation, `0600` in a `0700` directory:

```
~/.infergate-chat/history/<id>.json      # change with -history DIR
```

Delete a chat with the ✕ in the sidebar, or just remove the file. Incognito chats
never create a file: the browser does not send them to the server's history API.

## Privacy notes

- `/v1/*` (proxied to the gateway) and `/api/*` responses carry `Cache-Control: no-store`,
  so the browser's HTTP cache does not keep chat content.
- The gateway (infergate-lite) logs metadata only, never prompt or response text.
- Closing an incognito tab discards the conversation. Chat text can still pass
  through memory/swap, and a browser extension or Sync could see the page; this is
  not a hardened privacy tool.

## API (used by the page)

`GET /api/chats` · `GET|PUT|DELETE /api/chats/{id}` (id: `[a-z0-9-]{1,64}`).
