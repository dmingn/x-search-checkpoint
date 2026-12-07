# x-search-checkpoint

Keeps a read checkpoint for each X search query and links to `https://x.com/search`.

The server does not access X. It stores the queries and checkpoints in one JSON file.

## Run

### Local

```bash
go run ./cmd/x-search-checkpoint
```

`LISTEN_ADDR` sets the listen address. The default is `127.0.0.1:8083`.

`DATA_PATH` sets the JSON file. The default is `checkpoints.json` in the working directory.

### Docker

```bash
docker compose up --build
```

The server listens on `127.0.0.1:8083`. The JSON file is in the `x-search-checkpoint` volume at `/data/checkpoints.json`.

The heading shows the version. `go run` shows `devel`. The Docker image shows the `VERSION` build arg. CI sets that to the git ref name.

The process runs as uid 65532. The data directory must be writable by that user.
