# Go

A real-time, two-player game of Go. Start a game, send the link, play.

- **Backend:** Go (`net/http`, pure rules engine, MySQL)
- **Frontend:** React + TypeScript + plain CSS, SVG board, light and dark themes
- **Infra:** Docker images on a local Kubernetes (kind) cluster

## Run it

macOS or Linux:

```bash
make up
```

Windows, in cmd or PowerShell from the repository root ([details](#windows)):

```powershell
.\make up
```

Then open **http://localhost:8080**. To play both sides yourself, open the game link in a second browser
or a private window (each browser holds its own seat).

`make up` creates a local kind cluster, builds both images, loads them into the cluster, deploys
MySQL, the API and the web app, and waits until everything is ready. It is safe to re-run after changes.
`make down` deletes the cluster and its data.

### Prerequisites

| Tool | macOS | Windows |
| --- | --- | --- |
| Docker, running | Docker Desktop, OrbStack or colima | Docker Desktop (WSL 2 backend) |
| kind | `brew install kind` | `winget install Kubernetes.kind` |
| kubectl | `brew install kubectl` | `winget install Kubernetes.kubectl` |

Port 8080 must be free.

### Windows

`make.cmd` runs [`scripts/make.ps1`](scripts/make.ps1), a PowerShell version of every Makefile target, with
the same names (`.\make up`, `.\make down`, `.\make smoke`, ...). It needs nothing beyond the table above:

- It runs on Windows PowerShell 5.1, which ships with Windows. The execution policy is bypassed for that one
  script only; no setting changes.
- No `make`, bash, curl or jq on the host: `.\make smoke` runs the smoke test in a small Linux container on
  kind's Docker network, and `.\make test` uses a Go container when Go is not installed.
- `.gitattributes` checks every file out with LF line endings, so the shell script and Go sources are byte for
  byte the same as on macOS.

Inside WSL, the Unix instructions apply as they are.

### Without Kubernetes (dev servers)

```bash
make dev
```

Starts MySQL in Docker, installs the frontend with pnpm, builds and runs the Go API, and runs the Vite dev
server (`pnpm dev`, hot reload for the frontend); open **http://localhost:5173**. Ctrl-C stops both servers;
re-run after backend changes. MySQL keeps running for next time (`docker compose down` stops it). Needs Docker,
Go 1.25+, Node 22 and pnpm (`corepack enable`). The dev API listens on 8081, so it runs alongside `make up`. On Windows, `.\make dev` does the same.

### Other commands

| Command | What it does |
| --- | --- |
| `make test` | Rules-engine unit tests (needs Go; `.\make test` falls back to Docker) |
| `make smoke` | End-to-end API check against the running stack (needs `curl`, `jq`; `.\make smoke` runs it in Docker) |
| `make status` / `make logs` | Pods and services / tail the API logs |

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

### Repository layout

```
backend/
  cmd/server/          entry point: config, DB connect + migrate, HTTP server, graceful shutdown
  internal/game/       rules engine (pure Go, no I/O) + table-driven and randomized property tests
  internal/store/      MySQL access: row-locked update transaction, embedded migrations
  internal/sgf/        game record export (SGF FF[4])
  internal/api/        HTTP handlers, error→status mapping, SSE, in-process broadcast hub
  migrations/          schema (games, moves)
frontend/
  src/components/      board (SVG), player plates, move list, score table, result card, dialogs
  src/pages/           home (new game), game page
  src/use-game.ts      state from SSE + actions; never updates the board optimistically
  src/review.ts        past positions from the move log and each move's captures
deploy/                kind cluster config and kustomize manifests
scripts/smoke.sh       end-to-end HTTP check of every rule the API enforces
```

### Rules implemented

- 9×9, 13×13 or 19×19; the creator plays Black, White or a random colour; Black moves first; komi 7.5.
- Captures, suicide is illegal, **positional superko** (no move may recreate any earlier board position;
  this covers simple ko and longer cycles like triple ko).
- Two consecutive passes start counting: either player clicks groups to mark them dead, both accept, and
  any change withdraws acceptance. Either player can resume play instead. Resign any time.
- **Area scoring:** living stones + surrounded empty points; points bordering both colors (dame, seki) are neutral.
- **Undo by consent:** after moving, a player may ask to take that move back; the opponent allows or declines
  (playing on also declines). One request per move.

### Also

- **Names:** optional, entered when starting or joining and remembered in the browser; shown on the plates,
  status, move list, score and result, and written to the SGF.
- **Review:** open any move in the move list (or step with ← and →) to see the board as it was; Esc returns to
  the game. Play continues live meanwhile.
- **SGF export:** once a game is over, "Download SGF" on the game page, or `GET /api/games/{id}/sgf`, opens in any Go program.

### Testing

| What | How |
| --- | --- |
| Rules engine | `make test`: captures, suicide vs capture-that-looks-like-suicide, ko, snapback, a constructed superko cycle, scoring with dead stones, undo (including that an undone position no longer counts for superko), SGF output, plus 200 random games with random undos checking after every move that the advertised illegal points match what the engine rejects, no chain is left without liberties, replaying the log reproduces the game, and stepping through each move's captures rebuilds the board |
| HTTP API | `make smoke`: 51 checks covering auth (401), turn order (403), stale move numbers (409), ko/occupied/out-of-bounds (422), scoring, SSE delivery, undo requests, SGF download, colour choice and names |
| UI | Played in the browser: hover preview, ko hint, captures, keyboard play, scoring, review, undo both ways, mobile layout |

## Decisions and trade-offs

The full log, with alternatives for each choice, is in [DECISIONS.md](DECISIONS.md). The ones that shape the system:

- **The server owns the rules; the client owns nothing but rendering.** Rather than duplicating the rules in
  TypeScript, every state includes the currently illegal points with the reason. One implementation, no drift,
  and the UI can still explain "Ko" before you click.
- **The move log is the source of truth.** State is rebuilt by replaying moves (microseconds). It makes superko
  natural, keeps a full history for free, and means there is no second representation to fall out of sync.
  Trade-off: every request replays; an in-memory cache is an easy later optimisation.
- **REST + SSE instead of WebSockets.** Turn-based play only needs server push; SSE reconnects by itself and moves
  stay ordinary HTTP with meaningful status codes. Trade-off: one long-lived connection per viewer.
- **Correct writes across replicas, broadcast in one process.** Moves are serialised by a MySQL row lock and
  guarded by an expected move number (a double-click gets 409, never a stray stone), so writes are already safe
  with many replicas. Live updates go through an in-process hub, so the backend runs one replica with a
  `Recreate` rollout. Trade-off: no horizontal scaling and a few seconds' downtime per deploy.
- **Anonymous seat tokens instead of accounts.** Zero-friction start; tokens are 256-bit, stored only as SHA-256
  hashes. Trade-off: the seat lives in one browser's localStorage.
- **kind + kustomize + Make.** Reproducible on any machine with Docker, no Helm or ingress controller to install.
  `make up` only reports success once a request through nginx reaches the API and MySQL.

## Next steps

1. **Cross-replica live updates** (Redis pub/sub, or SSE streams polling a per-game version in MySQL) to run
   several backend replicas with rolling deploys and no downtime.
2. **Accounts and reconnecting from another device**, then ratings and matchmaking.
3. **Clocks** (Fischer or byo-yomi), with time stored server-side and the clock enforced at move validation.
4. **Analysis:** try variations from a reviewed position, and SGF import.
5. **Pass-and-play** on one screen, and handicap stones.
6. Frontend tests (component tests for the board's states, a Playwright run of a full game) and CI running
   `go test`, the smoke test and the frontend build on every push.
7. Abandoned-game cleanup and rate limiting on game creation.

## Time breakdown

| Phase | Time |
| --- | --- |
| Design questions and plan | |
| Rules engine and tests | |
| Persistence, API, SSE | |
| Frontend MVP | |
| Docker and Kubernetes | |
| Scoring UI | |
| Polish and bug fixes | |
| Documentation | |
| **Total** | |
