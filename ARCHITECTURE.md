# Architecture

How the project is set up. Why each piece was chosen is in [NOTES.md](NOTES.md) and, in full, [DECISIONS.md](DECISIONS.md).

```
browser ──HTTP──▶ nginx (frontend, 2 replicas) ──/api──▶ Go API (1 replica) ──▶ MySQL (StatefulSet + PVC)
        ◀──SSE────────────────────────────────────────┘
```

- **The server is the only rules authority.** `backend/internal/game` is a pure engine, and it manages captures, suicide, positional superko, passing, dead-stone marking, and area scoring. Each state the server sends lists the points that are currently illegal, so the UI never offers an illegal move. The server re-validates every move anyway.
- **MySQL stores the move log as the source of truth.** Each write locks the game row, replays the log through the engine, applies the action and appends the move, all in one transaction. Reads and the live stream replay without locking.
- **Moves are REST `POST`s; updates are Server-Sent Events.** Every event is a complete state snapshot, so players and spectators render exactly the same thing.

## Repository layout

```
backend/
  cmd/server/          entry point: config, DB connect + migrate, HTTP server, graceful shutdown
  internal/game/       rules engine (pure Go) + property tests
  internal/store/      MySQL access: row-locked update transaction, embedded migrations
  internal/sgf/        game record export (SGF FF[4])
  internal/api/        HTTP handlers, error→status mapping, SSE, in-process broadcast hub
  migrations/          MySQL database schema
frontend/
  src/components/      board (SVG), player plates, move list, score table, result card, dialogs
  src/pages/           home, game page
  src/use-game.ts      state from SSE + actions
  src/review.ts        past positions from the move log and each move's captures
deploy/                kind cluster config and kustomize manifests
scripts/smoke.sh       end-to-end HTTP check of every rule the API enforces
scripts/make.ps1       Windows version of the Makefile targets (run via make.cmd)
make.cmd               Windows entry point: .\make up
```

## Rules implemented

- Board is 9×9, 13×13 or 19×19.
- The creator chooses their colour.
- Black moves first; komi 7.5.
- Captures, suicide is illegal, **positional superko** (no move may recreate any earlier board position).
- Two consecutive passes start counting: either player clicks groups to mark them dead, both accept, and any change withdraws acceptance. Either player can resume play instead.
- **Area scoring:** living stones + surrounded empty points; points bordering both colors (dame, seki) are neutral.
- **Undo by consent:** after moving, a player may ask to take that move back; the opponent allows or declines.

## Extras

- **Names:** optional, entered when starting or joining and remembered in browser local storage. It is written to the SGF.
- **Review:** open any move in the move list to see the board as it was.
- **SGF export:** once a game is over, "Download SGF" on the game page, or via `GET /api/games/{id}/sgf`.

## Testing

| What | How |
| --- | --- |
| Rules engine | `make test`: captures, suicide vs capture-that-looks-like-suicide, ko, snapback, a constructed superko cycle, scoring with dead stones, undo, SGF output, plus 200 random games with random undos checking after every move that the advertised illegal points match what the engine rejects. |
| HTTP API | `make smoke`: 51 checks covering auth (401), turn order (403), stale move numbers (409), ko/occupied/out-of-bounds (422), scoring, SSE delivery, undo requests, SGF download, colour choice and names |
| UI | Played in the browser: hover preview, ko hint, captures, keyboard play, scoring, review, undo, mobile layout |

## Windows tooling

`make.cmd` runs [`scripts/make.ps1`](scripts/make.ps1), a PowerShell version of every Makefile target. It needs nothing beyond the prerequisites in README:

- Written for Windows PowerShell 5.1, which ships with Windows. Tested end to end under PowerShell 7; not yet run on Windows itself (see DECISIONS.md D27).
- No `make`, bash, curl or jq on the host: `.\make smoke` runs the smoke test in a small Linux container on
  kind's Docker network, and `.\make test` uses a Go container when Go is not installed.
- `.gitattributes` checks every file out with LF line endings, so the shell script and Go sources are byte for byte the same as on macOS.

