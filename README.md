# x-search-checkpoint

Keeps a read checkpoint for each X search query and links to `https://x.com/search`.

The server does not access X. It stores the queries and checkpoints in a SQLite database.

## Run

### Local

```bash
go run ./cmd/x-search-checkpoint
```

`LISTEN_ADDR` sets the listen address. The default is `127.0.0.1:8083`.

`DATA_PATH` sets the SQLite database. The default is `checkpoints.db` in the working directory.

`IMPORT_JSON_PATH` sets the JSON file imported when the database is first created. The default is `checkpoints.json` in the working directory. A missing or empty file leaves the database empty. The JSON file is not changed.

The page can export the current conditions as JSON and import a JSON file. Import replaces every stored condition.

### Docker

```bash
docker compose up --build
```

The server listens on `127.0.0.1:8083`. The database is in the `x-search-checkpoint` volume at `/data/checkpoints.db`. When that database is first created, `/data/checkpoints.json` is imported if it exists.

The heading shows the version. `go run` shows `devel`. The Docker image shows the `VERSION` build arg. CI sets that to the git ref name.

The process runs as uid 65532. The data directory must be writable by that user.
