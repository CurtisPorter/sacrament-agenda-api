# Sacrament Program API

A small Go HTTP service that accepts free-form text about a sacrament meeting, asks an
OpenRouter model to extract structured details, and fills the Word agenda template
`Sacrament_Meeting_Agenda_hybrid.docx` in `./data`.

If no file exists for the request date, a filled copy of
`Sacrament_Meeting_Agenda_hybrid.docx` is created, then exported to `.pdf` with
LibreOffice headless for printing. If one already exists, the new details are merged into
the saved program state (JSON) and the `.docx`/`.pdf` are re-rendered from the untouched
template; details not mentioned in the new request are preserved. Fields that are not
provided are skipped so the template's original underscore lines remain printable for
pencil entry.

## Running

```bash
export API_KEY="your-secret-key"
export UI_API_KEY="your-ui-secret-key"
export OPENROUTER_API_KEY="sk-or-..."
go run .
```

The API listens on `:8080` by default. Open `http://localhost:8080/` for the
React UI: enter your API key and the meeting details, then submit.

The UI is built with Vite from `web/`. `make run` builds it before starting the
server; to build it yourself:

```bash
cd web
npm install
npm run build
```

For frontend development with hot reload, run the Go server and `npm run dev` in
`web/` (Vite proxies `/api` and `/docs` to `:8080`).

### Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `API_KEY` | required | Shared secret for backend/API clients, sent as `X-API-Key` (or `Authorization: Bearer ...`) |
| `UI_API_KEY` | required | Separate shareable key for UI users, also accepted as `X-API-Key` (or `Authorization: Bearer ...`) |
| `OPENROUTER_API_KEY` | required | OpenRouter API key |
| `OPENROUTER_MODEL` | `openai/gpt-4o-mini` | Model used for extraction (tool calling required) |
| `OPENROUTER_BASE_URL` | `https://openrouter.ai/api/v1` | OpenAI-compatible endpoint |
| `OPENROUTER_TIMEOUT` | `60s` | Per-request timeout to the model |
| `OPENROUTER_SITE_URL` | empty | Sent as `HTTP-Referer` for OpenRouter rankings |
| `OPENROUTER_APP_NAME` | empty | Sent as `X-Title` |
| `DATA_DIR` | `./data` | Directory for dated `.docx`, `.pdf` and `.json` files |
| `TEMPLATE_PATH` | `./Sacrament_Meeting_Agenda_hybrid.docx` | Non-destructive `.docx` template used for new dates |
| `SOFFICE_PATH` | empty | Optional path to the LibreOffice executable (otherwise `soffice`/`libreoffice` on `PATH`) |
| `PORT` | `8080` | Listen port |
| `DEBUG` | `false` | Log full incoming and outgoing request payloads with API keys masked (`LOG_LEVEL=debug` is also accepted) |
| `GOOGLE_CLIENT_ID` | empty | Google OAuth client ID (enables Google Drive sync when all four Google variables are set) |
| `GOOGLE_CLIENT_SECRET` | empty | Google OAuth client secret |
| `GOOGLE_REFRESH_TOKEN` | empty | Google OAuth refresh token authorized for Drive |
| `GOOGLE_DRIVE_FOLDER_ID` | empty | ID of the Google Drive folder that receives the program files |

### Google Drive sync

When the four `GOOGLE_*` variables are set, every successful `POST /api/programs`
pushes `YYYY-MM-DD.docx` and `YYYY-MM-DD.pdf` into the configured Google Drive folder.
Local JSON program files are not uploaded. Existing files with the same name in that
folder are overwritten (updated in place) rather than duplicated. If the upload fails,
the local files remain saved and the request returns `502` with an error explaining the
Drive failure; retrying the request is safe.

To set it up:

1. Enable the **Google Drive API** in a Google Cloud project.
2. Create an **OAuth client ID** of type *Desktop app* and note its client ID and
   secret. Authorize a refresh token with the
   `https://www.googleapis.com/auth/drive` scope (for example with the OAuth 2.0
   Playground using your own OAuth credentials, or `rclone authorize "drive"`).
3. In Google Drive, create or choose a destination folder and copy its folder ID
   from the URL (`https://drive.google.com/drive/folders/<FOLDER_ID>`).
4. Set `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_REFRESH_TOKEN`, and
   `GOOGLE_DRIVE_FOLDER_ID` in `.env` (or the environment), then rebuild/restart.

If none of the four variables are set, Drive sync is disabled. If only some are
set, startup fails with a configuration error.

> **Big Pickle:** `big-pickle` is an OpenCode Console model (`opencode/big-pickle`), not
> an OpenRouter model at the time of writing. The model is configurable, so set
> `OPENROUTER_MODEL=big-pickle` if it becomes available, or point
> `OPENROUTER_BASE_URL`/`OPENROUTER_API_KEY` at an endpoint that serves it.

## Docker

```bash
cp .env.example .env      # set API_KEY, UI_API_KEY and OPENROUTER_API_KEY
docker compose up -d --build
```

The UI, API and docs are then at `http://localhost:8080`,
`http://localhost:8080/docs` and `http://localhost:8080/docs/openapi.json`.

- Dated `.docx`, `.pdf` and `.json` files persist in the host's `./data` directory.
- The `.docx` template is mounted read-only from the host, so you can edit it without rebuilding.
- The runtime image includes LibreOffice headless so `.docx` files are exported to `.pdf` on save. On a host without Docker, install `libreoffice`/`soffice` locally.
- The multi-stage Docker build compiles the React UI with Node and embeds the result in the Go binary, so no separate frontend container is needed.
- `HOST_PORT` changes the published port. The container runs as `UID`/`GID` (default
  `1000`) and its entrypoint fixes ownership of `./data` before dropping privileges, so
  a Docker-created `./data` directory is writable. Set `UID`/`GID` in `.env` and rebuild
  if your host user differs.
- `.env` is excluded from the image and used only for Compose variable interpolation.
- `SOFFICE_PATH` can point to a specific LibreOffice binary if needed; inside the image
  the default `soffice` from the installed `libreoffice` package is used.

## API

All endpoints except `GET /api/healthz` require:

```
X-API-Key: <your API_KEY or UI_API_KEY>
```

`API_KEY` is intended for backend/API clients and `UI_API_KEY` is the separate key
you can share with people using the UI. Both authenticate all protected API routes.

### `POST /api/programs`

Send the meeting details as the raw request body with `Content-Type: text/plain`:

```text
2026-12-27
Bishop Alan Reed presides; Mary Reed conducts. Sister Jones is on the organ.
Opening prayer by Brother Davis. Speakers: Ann Lee (faith) and Sam Lee (service).
We sing Amazing Grace, hymn 23. Ward business: Jane Doe sustained as Sunday
School teacher. Primary children sing 'I Am a Child of God' as the intermediate
item. Bishop Reed gives the benediction.
```

For example:

```bash
curl -X POST http://localhost:8080/api/programs \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: text/plain" \
  --data-binary @meeting-notes.txt
```

- The body is free-form text and may contain any of the program details in any order.
- The service looks for a date in the text (for example `2026-12-13`,
  `Sunday, Dec 13`, or `December 13, 2026`) and uses the year closest to today when the
  year is not stated. If no date is mentioned, it uses the nearest upcoming Sunday
  (today when today is Sunday). The resolved date determines the filenames
  (`data/2026-12-27.docx` and `data/2026-12-27.pdf`) and cannot be overridden by the model.

The response includes the resolved date, the extracted patch, the merged program, file
paths, and whether the file was newly created:

```json
{
  "date": "2026-12-27",
  "file": "data/2026-12-27.docx",
  "pdf_file": "data/2026-12-27.pdf",
  "json_file": "data/2026-12-27.json",
  "created": true,
  "extracted": { "presiding": "Bishop Alan Reed", "...": "..." },
  "program": { "presiding": "Bishop Alan Reed", "...": "..." },
  "message": "created new program from template",
  "drive_files": [
    { "name": "2026-12-27.docx", "id": "...", "link": "https://drive.google.com/file/d/.../view" },
    { "name": "2026-12-27.pdf", "id": "...", "link": "https://drive.google.com/file/d/.../view" }
  ]
}
```

`drive_files` is omitted when Google Drive sync is not configured.

### `GET /api/programs/{date}`

Returns the current `.docx` and `.pdf` for that date as file paths plus base64-encoded
contents, or `404` if none exists.

### `GET /api/programs/{date}/data`

Returns the current structured program data (JSON) for that date, or `404` if none exists.
This is the stored source-of-truth data used to render the `.docx` and `.pdf`.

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
| Program sequence | Ordered program after the sacrament hymn and before the closing hymn. The agent fills `sequence` with one item per element in order — e.g. "first Jerry, then Fred, then the intermediate hymn, then Joe" renders Jerry, Fred, hymn, Joe. Each item is either a `speaker` (`name`, optional `topic`) or an `intermediate_item` (`title`, optional `number`). An intermediate hymn named without a title or number is still saved as `{"kind": "intermediate_item"}` in its stated position and rendered as a placeholder. |
| Ward business | Announcements, Sustainings, Releases, Membership Records, Ordinances |
| Stake business | **Stake Business** |
| Visiting authorities | **Visiting Authorities** |
| Anything else | Stored in `notes` JSON (the hybrid Word template has no dedicated notes slot) |

The model is forced to call a `record_sacrament_program` tool whose JSON schema mirrors
the fields above. Empty fields are treated as "not provided".

All untrusted inputs (the date resolved from the free-form text and the free-form text
itself, plus the current saved program JSON) are wrapped in tagged blocks
(`<meeting_date>`, `<free_form_notes>`, `<current_program>`) with angle brackets escaped
as `&lt;` and `&gt;`.
The system prompt treats everything inside those tags as data, so text containing tags or
role markers cannot be interpreted as instructions or an agentic prompt.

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

- Structured state is saved as `data/YYYY-MM-DD.json` (source of truth) and rendered to
  `data/YYYY-MM-DD.docx`, then exported to `data/YYYY-MM-DD.pdf` with LibreOffice headless.
- Fields present in a request replace the corresponding values; fields absent from a
  request are left untouched in both the JSON and the printed template.
- The `.docx` template is never modified; each render starts from a fresh copy and only
  replaces populated underscore slots. Missing/null/empty values leave the original
  underscore lines intact for pencil entry.
- Repeated lists (announcements, sustainings, releases, membership records, ordinances,
  visiting authorities) are replaced as a whole when new items are supplied and are
  written into the template's repeating slots up to the template capacity (6 calling
  lines per releases/sustainings block, 3 membership rows with two names each, 4
  ordinance rows with two entries each, 2 first-speaker slots, 1 intermediate item slot,
  and 3 second-speaker slots).
- `sequence` (the ordered speaker/musical program) is patched: the agent is given the
  current saved program and asked to return the complete final sequence when changing it.
  As a safety net, a purely-additive update (only new items) is appended instead of
  replacing the existing sequence.
- If the notes mention a fast and testimony meeting, the regular-program option is
  removed; otherwise a regular program removes the fast and testimony option.
- After each create or update, the saved `.docx` and `.pdf` files are pushed to the
  configured Google Drive folder (see [Google Drive sync](#google-drive-sync)).
- `agenda_field_map.json` documents the paragraph/slot mapping used for the Word
  template. `notes` and `meeting_type` have no dedicated slot in the hybrid form; the
  hybrid form intentionally keeps both regular-program and fast-and-testimony blocks.

## Development

```bash
gofmt -w .
go vet ./...
go test ./...
go build ./...       # embeds web/dist, so build the UI first (make ui)
go generate ./...    # refresh docs/openapi.json
```

Or use `make test`, `make build`, `make ui`, and `make generate`. The UI source
lives in `web/` (`src/App.jsx` is the page).
