# infergate-chat

A very light chat UI for an OpenAI-compatible gateway such as
[infergate-lite](https://github.com/shubhamtyagihkt/infergate-lite). One Go
binary (standard library only) serves a single HTML page.

- Streams replies token by token; thinking models' `reasoning` is shown dimmed.
- **Image models** (those `/v1/models` marks `"type": "image"`): your message is the
  prompt and the reply is a picture, at the size picked in the header. Each prompt
  **Stop** stops waiting, but the backend still finishes the image.
- **Seed** (image models): leave on `auto`, or type one to reproduce a picture.
  The seed and full prompt are shown under each image.
- **Follow-ups** (image models): your message changes the last image's prompt and
  reuses its seed, so the composition stays close. A chat model can rewrite the
  prompt, or your text is just appended; **off** makes each message stand alone.
  This regenerates the picture; it does not edit the pixels.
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

Flags: `-listen` (default `127.0.0.1:3000`), `-gateway`, `-orchestrator` (default
`http://localhost:8090`), `-history`, `-ui-dir`.

`-ui-dir DIR` serves a built web UI, such as
[infergate-ui](https://github.com/shubhamtyagihkt/infergate-ui)'s `dist/`, instead
of the embedded page. Paths without a file extension that match no file get
`index.html`, so client-side routes survive a reload.

`/v1/agent/*` is proxied, unbuffered, to
[infergate-orchestrator](https://github.com/shubhamtyagihkt/infergate-orchestrator),
which runs the tools; the rest of `/v1/*` goes to the gateway. If the orchestrator
is down the reply is `502` with `error.code` `orchestrator_unavailable`.

## Testing

```sh
make test   # unit tests
make slt    # service level tests
```

`slt/` is a separate module, so the private `go.versusclub.in/arena` dependency
stays out of the main one. It builds the real binary and runs it with a real
infergate-lite, infergate-orchestrator and Ollama; nothing is faked. It needs:

- git access to the arena repo, and a running Ollama with `qwen2.5:0.5b` pulled
- infergate-lite checked out beside this repo (or `SLT_GATEWAY_DIR`)
- infergate-orchestrator beside this repo (or `SLT_ORCHESTRATOR_DIR`); without
  it, or before it serves `/v1/agent/chat`, the agent turn test is skipped

`SLT_OLLAMA_URL` and `SLT_OLLAMA_MODEL` override the Ollama defaults. No image
model is used, so image generation itself is not covered. CI needs the
`ARENA_READ_TOKEN` repository secret.

## Where history is stored

One file per conversation, `0600` in a `0700` directory:

```
~/.infergate-chat/history/<id>.json      # change with -history DIR
```

Generated images are PNG files in `<id>.images/` beside the chat. Delete a chat
with the ✕ in the sidebar, which removes both. Incognito chats never create a
file: the browser does not send them to the server's history API.

## Privacy notes

- `/v1/*` (proxied) and `/api/*` responses carry `Cache-Control: no-store`,
  so the browser's HTTP cache does not keep chat content.
- The gateway (infergate-lite) logs metadata only, never prompt or response text.
- Closing an incognito tab discards the conversation. Chat text can still pass
  through memory/swap, and a browser extension or Sync could see the page; this is
  not a hardened privacy tool.

## API (used by the page)

`GET /api/chats` · `GET|PUT|DELETE /api/chats/{id}` (id: `[a-z0-9-]{1,64}`) · `GET|PUT /api/chats/{id}/images/{name}.png`.
