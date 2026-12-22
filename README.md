# Sacrament Program API

A small Go HTTP service that accepts free-form text about a sacrament meeting, asks an
OpenRouter model to extract structured details, and fills a markdown agenda in `./data`.

If no file exists for the request date, a copy of
`sacrament_meeting_agenda_template.md` is created and filled in. If one already exists,
only the details supplied in the new request are updated; everything else is preserved.

## Running

```bash
export API_KEY="your-secret-key"
export OPENROUTER_API_KEY="sk-or-..."
go run .
```

The API listens on `:8080` by default.

### Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `API_KEY` | required | Shared secret clients must send as `X-API-Key` (or `Authorization: Bearer ...`) |
| `OPENROUTER_API_KEY` | required | OpenRouter API key |
| `OPENROUTER_MODEL` | `openai/gpt-4o-mini` | Model used for extraction (tool calling required) |
| `OPENROUTER_BASE_URL` | `https://openrouter.ai/api/v1` | OpenAI-compatible endpoint |
| `OPENROUTER_TIMEOUT` | `60s` | Per-request timeout to the model |
| `OPENROUTER_SITE_URL` | empty | Sent as `HTTP-Referer` for OpenRouter rankings |
| `OPENROUTER_APP_NAME` | empty | Sent as `X-Title` |
| `DATA_DIR` | `./data` | Directory for dated markdown files |
| `TEMPLATE_PATH` | `./sacrament_meeting_agenda_template.md` | Template used for new dates |
| `PORT` | `8080` | Listen port |

> **Big Pickle:** `big-pickle` is an OpenCode Console model (`opencode/big-pickle`), not
> an OpenRouter model at the time of writing. The model is configurable, so set
> `OPENROUTER_MODEL=big-pickle` if it becomes available, or point
> `OPENROUTER_BASE_URL`/`OPENROUTER_API_KEY` at an endpoint that serves it.

## Docker

```bash
cp .env.example .env      # set API_KEY and OPENROUTER_API_KEY
docker compose up -d --build
```

The API and docs are then at `http://localhost:8080` and
`http://localhost:8080/docs`.

- Dated markdown files persist in the host's `./data` directory.
- The template is mounted read-only from the host, so you can edit it without rebuilding.
- `HOST_PORT` changes the published port. The container runs as `UID`/`GID` (default
  `1000`) and its entrypoint fixes ownership of `./data` before dropping privileges, so
  a Docker-created `./data` directory is writable. Set `UID`/`GID` in `.env` and rebuild
  if your host user differs.
- `.env` is excluded from the image and used only for Compose variable interpolation.

## API

All endpoints except `GET /api/healthz` require:

```
X-API-Key: <your API_KEY>
```

### `POST /api/programs`

```json
{
  "date": "2026-12-27",
  "text": "Bishop Alan Reed presides; Mary Reed conducts. Sister Jones is on the organ. Opening prayer by Brother Davis. Speakers: Ann Lee (faith) and Sam Lee (service). We sing Amazing Grace, hymn 23. Ward business: Jane Doe sustained as Sunday School teacher. Bishop Reed gives the benediction.",
  "parts": {
    "musical numbers": "Primary children sing 'I Am a Child of God' as the intermediate item."
  }
}
```

- `date` is required and must be a real `YYYY-MM-DD` calendar date. It determines the
  filename (`data/2026-12-27.md`) and cannot be overridden by the model.
- `text` is free-form and may contain any of the program details in any order.
- `parts` is optional; each key is a label and each value is more free-form text. It is
  useful when the source text is already grouped by category.

The response includes the extracted fields, the file path, and whether the file was newly
created:

```json
{
  "date": "2026-12-27",
  "file": "data/2026-12-27.md",
  "created": true,
  "extracted": { "presiding": "Bishop Alan Reed", "...": "..." },
  "message": "created new program from template"
}
```

### `GET /api/programs/{date}`

Returns the current markdown for that date, or `404` if none exists.

### `GET /api/healthz`

Returns `{"status":"ok"}` (no API key required).

## API documentation

- `GET /docs` — interactive Swagger UI for the API (no API key required).
- `GET /docs/openapi.json` — the OpenAPI 3.0 specification as JSON, no API key required (also available from
  `/docs` with `Accept: application/json` or `?format=json`).

The specification is generated **at request time** from the same endpoint table and Go
request/response types that the server registers, so it cannot drift from the running
application: add or change an endpoint or a struct field and the document updates on the
next reload. Field descriptions come from `doc` struct tags.

Swagger UI assets are loaded from a CDN. If the browser is offline, `/docs` shows a link
to the raw specification instead.

A snapshot is also written to `docs/openapi.json` for source control:

```bash
go generate ./...   # or: make generate
```

`cmd/genspec` uses the same generator as the live endpoint.

## What the agent extracts

| Request detail | Template field(s) |
| --- | --- |
| Presiding / conducting | **Presiding**, **Conducting** |
| Opening / closing prayers | **Invocation**, **Benediction** |
| Organ accompaniment, music leader | **Organist**, **Music Leader** |
| Hymns and musical numbers | Opening / Sacrament / Closing Hymn, intermediate item |
| Program sequence | Ordered program after the sacrament hymn and before the closing hymn. The agent fills `sequence` with one item per element in order — e.g. "first Jerry, then Fred, then the intermediate hymn, then Joe" renders Jerry, Fred, hymn, Joe. Each item is either a `speaker` (`name`, optional `topic`) or an `intermediate_item` (`title`, optional `number`). |
| Ward business | Announcements, Sustainings, Releases, Membership Records, Ordinances |
| Stake business | **Stake Business** |
| Visiting authorities | **Visiting Authorities** |
| Anything else | Notes section appended near the end |

The model is forced to call a `record_sacrament_program` tool whose JSON schema mirrors
the fields above. Empty fields are treated as "not provided".

For ordered input, the extracted `sequence` looks like this:

```json
"sequence": [
  { "kind": "speaker", "name": "Jerry" },
  { "kind": "speaker", "name": "Fred" },
  { "kind": "intermediate_item", "title": "Amazing Grace", "number": "23" },
  { "kind": "speaker", "name": "Joe" }
]
```

`sequence` is the single source of truth for the speaker/musical-item portion of the program (no separate `speakers` or `intermediate_item` fields).

## Update behavior

- Fields present in a request replace the corresponding values in the markdown.
- Fields absent from a request are left untouched, whether still placeholders or already
  filled in by an earlier request or by hand.
- Repeated lists/tables (speakers, announcements, sustainings, releases, membership
  records, ordinances) are replaced as a whole when new items are supplied.
- If the notes mention a fast and testimony meeting, the regular-program option is
  removed; otherwise a regular program removes the fast and testimony option.

## Development

```bash
gofmt -w .
go vet ./...
go test ./...
go build ./...
go generate ./...   # refresh docs/openapi.json
```

Or use `make test`, `make build`, and `make generate`.
