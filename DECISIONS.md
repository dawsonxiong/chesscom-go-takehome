# Decisions

A running log of design decisions: what was chosen, what else was considered, and the trade-off.
Fixed by the brief: Docker + Kubernetes, MySQL, Go backend, React + HTML/CSS frontend.

---

## Game scope & rules

### D1. Board size — 9×9, 13×13, 19×19 selectable (default 9×9)
- **Alternatives:** 9×9 only; 19×19 only.
- **Why:** the engine is size-agnostic, so supporting all three is nearly free. 9×9 is the default because
  a game takes minutes, which suits newcomers and reviewers.
- **Trade-off:** UI must scale stones/labels across three sizes; SVG viewBox makes that trivial.

### D2. Ko & suicide — positional superko, suicide illegal
- **Alternatives:** simple ko only; situational superko.
- **Why:** simple ko misses rare cycles (triple ko, sending-two-returning-one) that would otherwise let a
  game loop forever. Positional superko subsumes simple ko and is about the same code: keep a set of every
  whole-board position seen and reject a move that recreates one.
- **Implementation note:** the history set stores exact board encodings (≤361 bytes) instead of Zobrist
  hashes — collision-free, and memory is trivial at Go game lengths.
- **Trade-off:** situational superko is technically more "fair" in exotic positions; not worth the extra
  explanation for players.

### D3. Scoring & game end — area scoring, 7.5 komi, dead-stone marking phase
- **Alternatives:** Tromp–Taylor (no dead-stone phase: everything on the board is alive);
  territory (Japanese) scoring.
- **Why:** without a marking phase casual players must capture every dead group, which feels broken.
  Area scoring is simpler and more robust than territory scoring (no seki/dame special cases).
- **Flow:** two consecutive passes → `scoring` phase. Either player toggles groups dead; both must accept;
  any change clears acceptances; either player can resume play. Resign is allowed at any time.
- **Trade-off:** the marking phase relies on agreement — a griefer can refuse to accept (they can only stall,
  and the opponent can resume play and capture). Built in two stages so the MVP is scoreable early.

### D4. Explicitly out of scope
Handicap, clocks/time control, undo requests, chat, AI opponent, accounts/ratings. Listed in next steps.
- *Refinement during build:* undo requests were added once the core game was done (D23).

## Play mode & identity

### D5. Online 2-player via invite link; extra visitors spectate
- **Alternatives:** local pass-and-play only; both; vs AI.
- **Why:** it's the real product shape and it exercises the real-time stack. Spectating falls out for free.
- **Trade-off:** testing needs two browser contexts. Pass-and-play is a nice-to-have on the same API.
- *Refinement during build:* opening the invite link shows a **Join as White** button rather than auto-joining.
  Auto-join would hand the seat to whoever (or whatever) opens the link first; one click is a cheap, deliberate
  confirmation.

### D6. Anonymous per-seat tokens (no accounts)
- **Alternatives:** guest accounts with session cookies; full auth.
- **Why:** zero-friction start, still prevents spectators or the opponent from moving for you.
  The client keeps a random 256-bit token per game in `localStorage`; MySQL stores only its SHA-256 hash.
- **Trade-off:** lose localStorage, lose the seat; no cross-device play. Accounts are a next step.

## Real-time & consistency

### D7. REST for actions + Server-Sent Events for updates
- **Alternatives:** WebSocket; polling.
- **Why:** turn-based play only needs server→client push. SSE auto-reconnects, is plain HTTP through
  k8s/nginx, and lets moves be ordinary `POST`s with meaningful status codes (403/409/422) that are easy
  to test. WebSocket would need a bespoke protocol, reconnection and heartbeats for no gain.
- **Trade-off:** one long-lived HTTP connection per viewer; proxies must not buffer (`proxy_buffering off`).

### D8. Single backend replica with an in-memory `Broker` interface
- **Alternatives:** MySQL version polling per SSE stream (multi-replica, no new infra); Redis pub/sub.
- **Why:** correct and simplest at this scale. Either alternative is a drop-in.
- *Refinement during build:* shipped as a concrete `Hub` type rather than an interface (house rule: no
  interface until a second implementation exists). Its `Publish`/`Subscribe` methods are the seam.
- *Found during build:* a rolling update briefly runs two backend pods, each with its own hub, so SSE viewers on
  the old pod missed moves made on the new one (caught by the smoke test running right after a deploy). The backend
  now deploys with `strategy: Recreate` so pods never overlap. Trade-off: a few seconds of downtime per deploy,
  during which EventSource reconnects and receives a full snapshot. Removing that downtime is exactly the
  cross-replica broadcast in next steps.
- **Trade-off:** no horizontal scaling of the backend yet. Listed in next steps.

### D9. Concurrency — row lock transaction + expected move number
- **Alternatives:** in-process mutex (single replica only); optimistic `version` check only.
- **Why:** `SELECT … FOR UPDATE` on the game row serialises writers across any number of replicas.
  Clients send the move number they expect, so a stale or double click gets `409` rather than an
  unintended move. `PRIMARY KEY (game_id, move_number)` is a final guard.

## Data

### D10. MySQL stores the move log as the source of truth
- **Alternatives:** board snapshot only; log + cached snapshot.
- **Why:** replaying ≤ a few hundred moves takes microseconds; superko needs full history anyway; the log
  gives move review and SGF export for free; no second representation that can drift.
- **Schema:**
  - `games`: `id` (short random public id), `board_size`, `komi`, `status`
    (`waiting|active|scoring|finished`), `black_token_hash`, `white_token_hash`, `dead_stones` (JSON),
    `black_accepted`, `white_accepted`, `winner`, `result`, `end_reason`, `created_at`, `updated_at`.
  - `moves`: `game_id`, `move_number`, `color`, `kind` (`play|pass|resign|resume`), `x`, `y`, `created_at`;
    PK `(game_id, move_number)`.
  - *Refinement during build:* `resume` (leave scoring, back to play) is logged as a move because it changes
    how later moves replay. Dead-stone marks and acceptances are mutable agreement state, so they live on
    the `games` row rather than in the log.
  - Migrations: embedded `.sql` files applied at backend startup.
- **Trade-off:** every request replays the game; fine here, cacheable later.

## Infrastructure

### D11. kind + kustomize + `make up`
- **Alternatives:** minikube + Helm; OrbStack/Docker Desktop built-in k8s.
- **Why:** kind is reproducible on any machine with Docker and doesn't depend on a desktop setting;
  kustomize ships inside `kubectl`; Helm templating is overkill for three services.
- **Topology:** MySQL StatefulSet + PVC + Secret; backend Deployment with probes; frontend nginx serving the
  SPA and proxying `/api` (same origin, no CORS); NodePort + kind port mapping → `localhost:8080`
  instead of installing an ingress controller.

## Code organisation

### D12. Monorepo: `backend/`, `frontend/`, `deploy/`
- **Alternatives:** Go binary embedding the SPA (single image); separate repos.
- **Why:** one place to review; `internal/game` has no I/O so the rules are pure and fully unit-tested.
  Two images mirrors how this would really be deployed.

### D13. Backend libraries — stdlib `net/http` + `database/sql` + `go-sql-driver/mysql`
- **Alternatives:** chi/gin + sqlc; GORM.
- **Why:** Go 1.22+ routing covers method + path params; two tables don't need an ORM; every query is visible.

## Frontend

### D14. Vite + React + TypeScript, SVG board, plain CSS
- **Alternatives:** Canvas board; div grid + Tailwind.
- **Why:** SVG is crisp at any size, gives per-intersection hit targets, CSS-animatable markers and
  accessibility labels. Plain CSS with variables honours "HTML/CSS". State lives in one `useGame` hook; no Redux.

### D15. Server sends illegal points; client never re-implements rules
- **Alternatives:** optimistic ghost everywhere + server rejection only; duplicate rules in TS.
- **Why:** the server stays the single authority, and the UI can still suppress the hover stone on a ko or
  suicide point and explain why. The server re-validates every move regardless.

### D16. Visual direction: calm, native-feeling, light and dark
Originally a moss/indigo light theme with Instrument Sans. Restyled before submission in Apple's design
language: semantic colour tokens with a `prefers-color-scheme: dark` variant, borders over shadows, and a warm
wood board in both themes.
- **Type:** Inter for text and Manrope for headings and large numbers, self-hosted through Fontsource so the
  fonts ship in the bundle and no request leaves the app. The restyle first used the system font stack;
  a web font looks the same on every OS. Trade-off: about 75 kB of variable fonts for English text (other scripts load only when used).
- **Rail, top to bottom:** player plates (opponent on top, you at the bottom; stones captured shown as a lid of
  prisoners), the turn card (one status line, any rule hint, the actions), the move list, then game details.
- **Resign asks first** in a dialog; a stray click should not end a game. Pass does not, since a single pass
  is undoable by playing on.
- **The result is a card over the board**, dismissible so the final position can be studied.
- **One mark everywhere:** a black stone with a white one laid over it by 30% of a stone, as a single
  `StoneMark` component (top bar, home, a drawn result, not-found page) and the same shape in `favicon.svg`. The
  favicon is transparent and carries its own `prefers-color-scheme` rule, so in a dark tab bar the black stone
  gains a light rim and in a light one the white stone gains a soft edge, as the in-app chips do.
- **The rail never squeezes the move list away.** The rail grows past the board's height rather than shrinking
  the move list below four rows; during counting the score table needs that room.

## Made during the build

### D17. Board interaction details
- **Illegal points explain themselves.** Hovering a ko or suicide point shows a dashed ring and a short label
  ("Ko", "No liberties") instead of silently refusing the click. Clicks there never reach the server.
- **Only the newest stone animates in; captured stones fade out.** The server sends snapshots, so the board
  diffs consecutive snapshots to find captures. Animating every stone on page load read as flicker.
- **Keyboard play.** The board is focusable; arrow keys move a cursor, Enter plays or toggles a dead group, and the
  cursor position is announced to screen readers. Mouse and keyboard share one cursor.
- **The tab title says "Your move"** so a player waiting in another tab knows when to come back.
- **"You play White" when the game starts.** A short label over the board, since a Random seat or a joiner
  otherwise has to work out their colour from the plates. It never blocks a click, any click dismisses it, and it
  shows once per game (remembered in `localStorage`), so a reload does not repeat it.
- **Alternatives:** a confirm-before-placing step (common on mobile Go servers) was skipped; misclicks matter
  less on 9×9 with hover previews, and it adds a tap to every move.

### D18. Deploy readiness is end-to-end
- `make up` waits for Kubernetes rollouts **and** for a request through nginx to reach the API and MySQL before
  printing the URL. `kubectl rollout status` alone reported success a moment before a `Recreate` swap landed,
  which the smoke test caught as 502s.
- Pods sleep 5s in `preStop` so a terminating pod keeps serving until the Service stops routing to it.

### D19. Tooling
- Frontend: pnpm, TypeScript strict, oxlint. Backend: `go vet`, `gofmt`. No test or lint dependency was added to
  the Go module; the engine tests use only the standard library.

### D20. Every state carries the full move log
- **Alternatives:** a separate `/moves` endpoint fetched on demand; sending only the new move over SSE.
- **Why:** the move list needs the whole log, and snapshots keep the client stateless: a reconnect or a missed
  event repairs itself. A 19×19 game is a few hundred short entries, so the payload stays small. If it ever
  matters, SSE can send deltas keyed by move number.

### D21. The UI explains counting while it happens
Counting is the step new players get stuck on, so the turn card says what to do (click dead groups, then
accept), that changing the dead stones withdraws both acceptances, and when the opponent is waiting on you.
Copying the invite link reports failure, because the Clipboard API is unavailable outside a secure context
(plain HTTP on a LAN address); the link is also shown in a selectable field.

### D22. The creator picks Black, White or Random
- **Server draws "Random"** (`crypto/rand`), so a client cannot bias it, and the creator learns their colour from
  the response. The joiner takes whichever seat is open; Black still moves first, so a creator playing White
  waits for the joiner's first move.
- **Default is Black**, the previous behaviour, so an API call without `color` behaves as before.
- **Schema:** `black_token_hash` became nullable (migration 002); "waiting" now means either seat is empty.

### D23. Undo by consent, logged as a move
- **Rule:** you may ask to take back only your own latest play or pass, before the opponent replies; the
  opponent allows or declines, and playing on declines. One request per move, so a declined request can't nag.
  Only while in play: counting already has Resume.
- **Alternatives:** deleting the move row (the log stops being append-only and loses what happened); undo
  without consent (fine for pass-and-play, not for two people); undoing back to your move after the opponent
  replied (OGS allows it, but it removes the opponent's move too, which needs more explaining than it is worth).
- **How:** an accepted undo appends an `undo` entry and the engine rebuilds from the remaining moves. Rebuilding
  instead of reversing keeps captures, passes and the superko history exact: the undone position no longer
  counts, so the same move can be played again. The open request is transient state on the game row, like
  scoring acceptance (migration 003).
- **Consequence:** `moveNumber` can now go down, so states carry a `version` (log entries, undos included) that
  only increases, and clients order snapshots by it.

### D24. Review steps through the move log without client rules
- Each play in the state carries the stones it captured, so the client rebuilds any past position by placing
  and removing stones: no rules in TypeScript (D15 holds), no extra request, and stepping is instant.
- **Alternatives:** a positions endpoint (a round trip per step or a large payload); replaying the rules in TS.
- Reviewing never pauses the game: turn, hints and actions stay live; the board shows the past position read-only
  with a "Back to Game" bar. ← and → step, Esc returns, except while the board or a text field has focus.

### D25. SGF export on the server
- Written by the Go side from the same replay as everything else (`internal/sgf`, FF[4], `RU[Chinese]` as the
  closest match to area scoring with superko), so a finished game is exportable by URL.
- **Only once the game is over** (409 `game_not_finished` before then). The Download SGF link appears with the
  result, and every exported record carries one (`RE`).
- Resume and resign entries are not SGF moves: play simply continues after passes, and resignation goes in RE.

### D26. Optional player names
- Asked on the home page and in the join form, prefilled from `localStorage` so a returning player types it
  once. Empty means unnamed, and the UI falls back to "Black" / "White"; the colour is always shown beside a name
  (stone, and in the screen-reader label).
- **Server-side cleaning:** trimmed, whitespace collapsed, at most 24 characters (VARCHAR(24)), control and
  format characters rejected (format characters such as U+202E can reverse displayed text). Names are only
  rendered as text, so no HTML escaping is involved; the SGF writer escapes `]` and `\`.
- Stored on the game row (`black_name`, `white_name`, migration 004), not with the seat token, so spectators and
  the SGF see them. No uniqueness or accounts: two players may both be "Alex".

### D27. Windows runs the same stack through PowerShell, not a different setup
- **What:** `make.cmd` → `scripts/make.ps1`, target for target with the Makefile, plus `.gitattributes` forcing
  LF so a Windows checkout matches. Docker images, kind and the manifests were already OS-neutral; only the
  host-side glue was POSIX shell.
- **Alternatives:** require WSL (works, but is a second environment to set up and explain); require GNU make plus
  Git Bash (two extra installs, and `make` recipes still assume a POSIX shell); a Go task runner (would make Go a
  prerequisite for `up`, which today needs only Docker, kind and kubectl).
- **Why PowerShell 5.1:** it is on every Windows machine. The script stays ASCII and avoids PowerShell 7 syntax.
- **Host tools kept to the minimum:** the smoke test (bash, curl, jq) runs in an Alpine container attached to
  kind's Docker network and calls the frontend NodePort on the node directly, so it also behaves the same on
  every Docker setup. Unit tests fall back to the Go image.
- **Verified:** `make.ps1` under PowerShell 7 (Linux, in a container with the Docker socket and kind's network)
  ran `up`, `status`, `smoke` (51 checks) and `test` (Go image) end to end; only `kind load` was stubbed there,
  because kind cannot stream images into its node from inside a container. The smoke script also passed from a
  CRLF copy. That run caught two PowerShell traps now fixed: a helper named `Kubectl` called itself (names
  resolve case-insensitively and functions win over programs, so `Run` now resolves programs only), and an
  unquoted `pods,svc,pvc` became three arguments. **Not yet run on Windows itself** or on Windows PowerShell 5.1.
