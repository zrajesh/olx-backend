# olx-backend

Backend for an OLX-style classifieds marketplace, written in Go with Postgres.

Design notes live in [`docs/system-design`](docs/system-design): the high-level design and the data-driven design approach.

## Stack

- Go (`net/http`, `log/slog`)
- Postgres (`pgx`), migrations with `golang-migrate`
- Docker Compose for local Postgres

## Getting started

Requires Go, Docker and `make`.

```sh
cp .env.example .env   # PORT, ENV, DATABASE_URL
make db-up             # start local Postgres
make migrate-up        # create tables
make seed              # optional sample listings
make run               # API on http://localhost:3030
```

## API

| Method | Path | Description |
|---|---|---|
| GET | `/health` | Health check |
| GET | `/listings` | Latest 100 listings |
| POST | `/listings` | Create a listing, returns `201` with `{"id": "<uuid>"}` |
| DELETE | `/listings/{id}` | Delete a listing, returns `204` |

Create body (`price` is a whole number in rupees):

```json
{ "title": "Phone", "description": "Great phone", "price": 99, "city": "Mumbai" }
```

Errors are JSON with a stable `code`, for example `malformed_json` (400), `not_found` (404), `validation_failed` (422) or `internal_error` (500):

```json
{ "error": { "error": "invalid body", "code": "malformed_json" } }
```

## Make targets

| Target | What it does |
|---|---|
| `build` / `run` | Build or run the API |
| `migrate-up` / `migrate-down` | Apply or roll back migrations |
| `migrate-force v=<n>` | Reset a dirty migration version (`-1` for none) |
| `seed` | Load sample data (refuses if listings already has rows) |
| `db-up` / `db-down` | Start or stop local Postgres |
| `db-reset` | Wipe local data and restart Postgres |
| `db-clean` | Remove the container, volume, network and image |

## Layout

```
cmd/        api, migrate, seed entrypoints
internal/   config, db, handlers, httpx (errors), middleware
migrations/ SQL migrations
seeds/      sample data
docs/       system design
```
