# Go

A real-time, two-player game of Go. Start a game, send the link, play.

- **Backend:** Go (`net/http`, pure rules engine, MySQL)
- **Frontend:** React + TypeScript + plain CSS, SVG board
- **Infra:** Docker images on a local Kubernetes (kind) cluster

## Run it

```bash
make up
```

Then open **http://localhost:8080**. To play both sides yourself, open the game link in a second browser
or a private window (each browser holds its own seat).

`make up` creates a local kind cluster, builds both images, loads them into the cluster, deploys
MySQL, the API and the web app, and waits until everything is ready. It is safe to re-run after changes.
`make down` deletes the cluster and its data.

### Prerequisites

| Tool | Install (macOS) |
| --- | --- |
| Docker (Docker Desktop, OrbStack or colima), running | https://docs.docker.com/get-docker/ |
| kind | `brew install kind` |
| kubectl | `brew install kubectl` |

Port 8080 must be free.

### Other commands

| Command | What it does |
| --- | --- |
| `make test` | Rules-engine unit tests (needs Go) |
| `make smoke` | End-to-end API check against the running stack (needs `curl`, `jq`) |
| `make status` / `make logs` | Pods and services / tail the API logs |
| `make dev` | Start MySQL only, for a fast loop: `cd backend && go run ./cmd/server` and `cd frontend && pnpm dev` (http://localhost:5173) |

## Architecture

```
browser ──HTTP──▶ nginx (frontend, 2 replicas) ──/api──▶ Go API (1 replica) ──▶ MySQL (StatefulSet + PVC)
        ◀──SSE────────────────────────────────────────┘
```

- **The server is the only rules authority.** `backend/internal/game` is a pure engine (no I/O):
  captures, suicide, positional superko, passing, dead-stone marking, area scoring. Each state the
  server sends lists the points that are currently illegal (ko, suicide), so the UI never offers an
  illegal move, and the server re-validates every move anyway.
- **MySQL stores the move log as the source of truth.** Each request locks the game row, replays the
  log through the engine, applies the action and appends the move in one transaction.
- **Moves are REST `POST`s; updates are Server-Sent Events.** Every event is a complete state snapshot,
  so players and spectators render exactly the same thing.

See [DECISIONS.md](DECISIONS.md) for every decision, its alternatives and trade-offs.
