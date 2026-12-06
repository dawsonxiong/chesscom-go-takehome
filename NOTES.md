# Notes

Main decisions and trade-offs, what I would do next, and time spent on each part. The full decision log is in [DECISIONS.md](DECISIONS.md).

## Decisions and trade-offs

- **The server owns the rules, the client just renders.** No rules logic is written in TypeScript. Each state snapshot lists
  the currently illegal points and why, so the UI can flag them before the click.
- **The move log is the source of truth.** State is rebuilt by replaying the log, which makes positional superko straightforward and gives full history export for free.
  - Trade-off: every request replays the game. Cheap at Go game lengths, and easy to cache later.
- **REST + SSE over WebSockets.** Turn-based play only needs server push. SSE reconnects on its own, and moves stay plain `POST`s with meaningful status codes (403, 409, 422).
  - Trade-off: one long-lived connection per viewer.
- **Writes are safe across replicas; broadcast isn't yet.** A `SELECT … FOR UPDATE` row lock plus an expected move number serialise moves, so a double-click gets a 409 instead of a second stone. Live updates go through an in-process hub, so the backend runs as a single replica with a `Recreate` rollout.
  - Trade-off: no horizontal scaling, and a few seconds of downtime per deploy.
- **Anonymous seat tokens instead of accounts.** 256-bit random tokens, stored only as SHA-256 hashes.
  - Trade-off: the seat is tied to one browser's localStorage.
- **kind + kustomize + Make.** Reproducible anywhere Docker runs, with no Helm or ingress controller. `make up` only reports ready once a request through nginx reaches the API and MySQL.

## Next steps

1. **Multiple backend replicas.** Swap the in-process hub for Redis pub/sub so every pod sees every move, then
   switch to rolling deploys.
2. **Accounts.** Tie seats to a user instead of a browser, so a game can be resumed on another device.
3. **Ratings and matchmaking.** Calculate Glicko-2 ratings after each game, and add a queue that pairs players by rating.
4. **Clocks.** Store remaining time per player on the game row and check it when validating each move.
5. **Analysis.** Branch variations off a reviewed position, and import SGF into the same move log.
6. **Housekeeping.** A job that expires abandoned games, and rate limiting on game creation.

## Time breakdown

Much of this ran in parallel: I worked alongside Claude agents.

| Phase | What happened | Time |
| --- | --- | --- |
| 1. Plan with Opus | Answered its design questions (rules, play mode, real-time, schema, Kubernetes, layout, frontend) and agreed a plan ordered for an early playable game | 10min|
| 2. Opus builds the MVP | Rules engine and tests, MySQL + REST + SSE, React SVG board, Docker images and `make up` on kind, scoring, first docs. I reviewed each step | 30min|
| 3. Prompted changes | Redesign, colour choice, undo by consent, move review, SGF export, player names | 60min|
| 4. My own frontend work | Fixed and refined the UI by hand: game-not-finished state, typography, colour announcement, cleanup, Windows support | 140min|
| **Total** | | 4hr|
