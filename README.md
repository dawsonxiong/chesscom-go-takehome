# Go

A real-time, two-player game of Go.

- **Backend:** Go (`net/http`, MySQL)
- **Frontend:** React + TypeScript + CSS
- **Infra:** Docker images on a local Kubernetes (kind) cluster

**For reviewers:** decisions, trade-offs, next steps and time breakdown are in [NOTES.md](NOTES.md). How it's
built and tested is in [ARCHITECTURE.md](ARCHITECTURE.md); the full decision log is [DECISIONS.md](DECISIONS.md).

## Run it

macOS or Linux:

```bash
make up
```

Windows, in cmd or PowerShell from the repository root:

```powershell
.\make up
```

Then open **http://localhost:8080**. To play both sides, open the game link in a second browser or private window.

`make up` creates a local kind cluster, builds both images, loads them into the cluster, deploys
MySQL, the API and the web app. It is safe to re-run after changes. `make down` deletes the cluster and its data.

### Prerequisites

| Tool | macOS | Windows |
| --- | --- | --- |
| Docker, running | Docker Desktop, OrbStack or colima | Docker Desktop (WSL 2 backend) |
| kind | `brew install kind` | `winget install Kubernetes.kind` |
| kubectl | `brew install kubectl` | `winget install Kubernetes.kubectl` |

Port 8080 must be free.

### Without Kubernetes (dev servers)

```bash
make dev
```

Starts MySQL in Docker, the Go API and the Vite dev server together; open **http://localhost:5173**. Needs
Docker, Go 1.25+, Node 22 and pnpm (`corepack enable`). The frontend hot-reloads, but re-run after backend
changes. The dev API listens on 8081, so it runs alongside `make up`. On Windows, `.\make dev` does the same.

### Other commands

| Command | What it does |
| --- | --- |
| `make test` | Rules-engine unit tests |
| `make smoke` | End-to-end API check against the running stack |
| `make status` / `make logs` | Pods and services / tail the API logs |

## Features

- 9×9, 13×13 or 19×19 board size. Pick Black, White or random
- Invite a friend via link, others can spectate
- Full rules on the server: captures, no suicide, positional superko, area scoring with 7.5 komi
- Live updates for both players; illegal points (ko, suicide) explain themselves before you click
- Counting after two passes: mark dead groups together, both accept
- Undo by consent, resign, optional player names
- Review any past move, and download the finished game as SGF
