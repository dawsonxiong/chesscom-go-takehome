import { useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import type { Color, GameState } from "../api";
import { Board, type BoardMode } from "../components/board";
import { PlayerPlate } from "../components/player-plate";
import { ScorePanel } from "../components/score-panel";
import { useGame, type Connection } from "../use-game";

const name = (c: Color) => (c === "black" ? "Black" : "White");

/** One sentence that tells this viewer what is happening right now. */
function statusLine(s: GameState, me: Color | null): string {
  switch (s.status) {
    case "waiting":
      return me === "black" ? "Waiting for your opponent to join." : "White's seat is open.";
    case "active": {
      const passed = s.lastMove?.kind === "pass" ? `${name(s.lastMove.color)} passed. ` : "";
      if (me === s.toMove) return `${passed}Your move.`;
      if (me) return `${passed}Waiting for ${name(s.toMove)}.`;
      return `${passed}${name(s.toMove)} to play.`;
    }
    case "scoring": {
      if (!me) return "Both players passed. The players are agreeing on the count.";
      const them: Color = me === "black" ? "white" : "black";
      if (s.accepted[me] && !s.accepted[them]) return `Waiting for ${name(them)} to accept the count.`;
      if (s.accepted[them])
        return `${name(them)} accepted this count. Accept to finish, or change the dead stones.`;
      return "Both players passed. Click any dead groups to remove them, then accept the count.";
    }
    case "finished":
      if (s.endReason === "resign") return `${name(s.winner!)} wins by resignation.`;
      if (!s.winner) return "The game is a draw.";
      return `${name(s.winner)} wins by ${s.result!.split("+")[1]} points.`;
  }
}

function ConnectionPill({ connection }: { connection: Connection }) {
  if (connection === "live") return null;
  const text = connection === "connecting" ? "Connecting…" : "Reconnecting…";
  return (
    <span className="pill" role="status">
      {text}
    </span>
  );
}

function InviteLink() {
  const [copied, setCopied] = useState(false);
  const url = window.location.href;
  const copy = async () => {
    await navigator.clipboard.writeText(url);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 2000);
  };
  return (
    <div className="invite">
      <span className="invite__label">Send this link to your opponent</span>
      <div className="invite__row">
        <input className="invite__url" value={url} readOnly onFocus={(e) => e.target.select()} />
        <button className="button" onClick={copy}>
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
    </div>
  );
}

export function GamePage() {
  const { id = "" } = useParams();
  const g = useGame(id);
  const [confirmResign, setConfirmResign] = useState(false);

  // The tab title tells a player in another tab when it is their turn.
  const yourMove = g.state?.status === "active" && g.state.toMove === g.myColor;
  useEffect(() => {
    document.title = yourMove ? "Your move: Go" : "Go";
    return () => {
      document.title = "Go";
    };
  }, [yourMove]);

  if (g.notFound) {
    return (
      <main className="empty">
        <h1>Game not found</h1>
        <p>The link may be mistyped, or the game was never created.</p>
        <Link className="button button--primary" to="/">
          Start a new game
        </Link>
      </main>
    );
  }
  if (!g.state) {
    return <main className="empty" aria-busy="true" />;
  }

  const s = g.state;
  const me = g.myColor;
  // Opponent on top, you at the bottom; spectators see White on top.
  const bottom: Color = me ?? "black";
  const top: Color = bottom === "black" ? "white" : "black";

  let mode: BoardMode = "view";
  if (me && s.status === "active" && s.toMove === me && !g.pending) mode = "play";
  if (me && s.status === "scoring") mode = "score";

  const canAct = me !== null && s.status === "active";

  return (
    <div className="game-shell">
      <header className="topbar">
        <Link to="/" className="wordmark">
          Go
        </Link>
        <div className="topbar__meta">
          <ConnectionPill connection={g.connection} />
          {s.moveNumber > 0 && <span className="move-count">Move {s.moveNumber}</span>}
        </div>
      </header>

      <main className="game">
        <div className="game__board">
          <Board state={s} mode={mode} myColor={me} onPlay={g.play} onToggleDead={g.toggleDead} />
        </div>

        <aside className="rail" aria-label="Game controls">
          <PlayerPlate color={top} state={s} isMe={me === top} />

          <div className="rail__middle">
            <p className={`status${s.status === "finished" ? " status--result" : ""}`} aria-live="polite">
              {statusLine(s, me)}
            </p>

            {s.status === "waiting" && me === "black" && <InviteLink />}
            {s.status === "waiting" && !me && (
              <button className="button button--primary" onClick={g.join}>
                Join as White
              </button>
            )}

            {canAct && (
              <div className="actions">
                <button
                  className="button"
                  onClick={g.pass}
                  disabled={s.toMove !== me || g.pending}
                >
                  Pass
                </button>
                {confirmResign ? (
                  <>
                    <button
                      className="button button--danger"
                      onClick={() => {
                        setConfirmResign(false);
                        g.resign();
                      }}
                    >
                      Confirm resign
                    </button>
                    <button className="button button--quiet" onClick={() => setConfirmResign(false)}>
                      Cancel
                    </button>
                  </>
                ) : (
                  <button className="button button--quiet" onClick={() => setConfirmResign(true)}>
                    Resign
                  </button>
                )}
              </div>
            )}

            {(s.status === "scoring" || s.endReason === "score") && <ScorePanel state={s} />}

            {s.status === "scoring" && me && (
              <div className="actions">
                <button
                  className="button button--primary"
                  onClick={g.accept}
                  disabled={s.accepted[me] || g.pending}
                >
                  {s.accepted[me] ? "Accepted" : "Accept count"}
                </button>
                <button className="button button--quiet" onClick={g.resume} disabled={g.pending}>
                  Resume play
                </button>
              </div>
            )}

            {s.status === "finished" && (
              <Link className="button button--primary button--self-start" to="/">
                New game
              </Link>
            )}

            {g.error && (
              <p className="notice" role="alert">
                {g.error}
              </p>
            )}
          </div>

          <PlayerPlate color={bottom} state={s} isMe={me === bottom} />
        </aside>
      </main>
    </div>
  );
}
