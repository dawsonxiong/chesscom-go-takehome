import { useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import {
  api,
  colorName,
  MAX_NAME_LENGTH,
  playerName,
  pointLabel,
  type Color,
  type GameState,
} from "../api";
import { Board, type BoardMode } from "../components/board";
import { ConfirmDialog } from "../components/confirm-dialog";
import { MoveList } from "../components/move-list";
import { PlayerPlate } from "../components/player-plate";
import { ResultCard } from "../components/result-card";
import { ScorePanel } from "../components/score-panel";
import { reviewState } from "../review";
import { loadName } from "../seats";
import { useGame, type Connection } from "../use-game";

const other = (c: Color): Color => (c === "black" ? "white" : "black");
/** The seat a joining player gets: the creator may have taken either colour. */
const openSeat = (s: GameState): Color => (s.seats.black ? "white" : "black");

/** One sentence that tells this viewer what is happening right now. */
function statusLine(s: GameState, me: Color | null): string {
  const name = (c: Color) => playerName(s, c);
  switch (s.status) {
    case "waiting":
      if (me) return "Waiting for your opponent to join";
      return `${colorName(openSeat(s))}'s seat is open`;
    case "active":
      if (me === s.toMove) return "Your move";
      if (me) return `Waiting for ${name(s.toMove)}`;
      return `${name(s.toMove)} to play`;
    case "scoring": {
      // Short headline; the instructions live in a hint below it.
      if (!me) return "Counting the score";
      const them: Color = me === "black" ? "white" : "black";
      if (s.accepted[me] && !s.accepted[them]) return `Waiting for ${name(them)} to accept`;
      if (s.accepted[them]) return `${name(them)} accepted the count`;
      return "Count the score";
    }
    case "finished":
      if (s.endReason === "resign") return `${name(s.winner!)} wins by resignation`;
      if (!s.winner) return "The game is a draw";
      return `${name(s.winner)} wins by ${s.result!.split("+")[1]} points`;
  }
}

/**
 * Rules that are easy to miss in the moment: a pass that one more pass turns
 * into counting, and a ko recapture that is blocked for this move.
 */
type Hint = { text: string; tone: "info" | "danger" };

function hints(s: GameState, me: Color | null): Hint[] {
  const name = (c: Color) => playerName(s, c);
  const out: Hint[] = [];
  const info = (text: string) => out.push({ text, tone: "info" });
  if (s.status === "scoring") {
    if (!me) info("Both players passed. They are marking dead stones and agreeing on the count.");
    else if (s.accepted[me]) info("Changing the dead stones withdraws both acceptances.");
    else info("Both players passed. Click any dead group to remove it, then accept the count.");
    return out;
  }
  if (s.status === "waiting" && me) {
    // Says which colour a "Random" creator was given.
    const first = me === "black" ? "You move first" : "Black moves first";
    info(`You play ${name(me)}. ${first} once your opponent joins.`);
  }
  if (s.status !== "active") return out;
  if (s.lastMove?.kind === "pass") {
    const passer = s.lastMove.color;
    if (me === passer) info(`You passed. If ${name(s.toMove)} passes too, the game moves to counting.`);
    else if (me) info(`${name(passer)} passed. If you pass too, the game moves to counting.`);
    else info(`${name(passer)} passed. One more pass moves the game to counting.`);
  }
  // An undo request addressed to you gets its own prompt with buttons.
  if (s.undoRequest === me && me) info(`You asked ${name(other(me))} to undo your last move.`);
  else if (s.undoRequest && !me) info(`${name(s.undoRequest)} asked to undo their last move.`);
  else if (s.undoDeclined && me && s.lastMove?.color === me) {
    info(`${name(other(me))} declined to undo your last move.`);
  }
  const ko = s.illegal.find((i) => i.reason === "ko");
  if (ko && me === s.toMove) {
    out.push({
      text: `Ko: you can't retake at ${pointLabel(ko.point, s.size)} this move. Play elsewhere first.`,
      tone: "danger",
    });
  }
  return out;
}

/**
 * Copies this game's URL. The Clipboard API is missing or rejects outside a
 * secure context (e.g. plain HTTP on a LAN address), so failure is reported
 * instead of silently doing nothing.
 */
function useCopyLink() {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setState("copied");
    } catch {
      setState("failed");
    }
    window.setTimeout(() => setState("idle"), 2000);
  };
  const labels = { idle: "", copied: "Copied", failed: "Copy failed" };
  return { copy, label: labels[state] };
}

function CopyLinkButton() {
  const { copy, label } = useCopyLink();
  return (
    <button className="button button--small" onClick={copy}>
      {label || "Copy Link"}
    </button>
  );
}

/** The open seat, with an optional name prefilled from this browser's last game. */
function JoinForm({ seat, onJoin }: { seat: Color; onJoin: (name: string) => void }) {
  const [name, setName] = useState(loadName);
  return (
    <form
      className="join"
      onSubmit={(e) => {
        e.preventDefault();
        onJoin(name);
      }}
    >
      <input
        className="text-field join__name"
        aria-label="Your name (optional)"
        placeholder="Your name (optional)"
        value={name}
        onChange={(e) => setName(e.target.value)}
        maxLength={MAX_NAME_LENGTH}
        autoComplete="nickname"
        spellCheck={false}
      />
      <button className="button button--primary" type="submit">
        Join as {colorName(seat)}
      </button>
    </form>
  );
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
  const { copy, label } = useCopyLink();
  return (
    <div className="invite">
      <div className="invite__row">
        {/* Selectable, so the link can still be copied by hand if the clipboard is unavailable. */}
        <input
          className="invite__url"
          aria-label="Invite link"
          value={window.location.href}
          readOnly
          onFocus={(e) => e.target.select()}
        />
        <button className="button" onClick={copy}>
          {label || "Copy"}
        </button>
      </div>
    </div>
  );
}

export function GamePage() {
  const { id = "" } = useParams();
  const g = useGame(id);
  const [confirmResign, setConfirmResign] = useState(false);
  const [resultClosed, setResultClosed] = useState(false);
  // Moves shown while stepping back through the game; null is the live game.
  // An undo can shorten the game, so anything at or past the end is live.
  const [viewAt, setViewAt] = useState<number | null>(null);
  const total = g.state?.moves.length ?? 0;
  const at = viewAt !== null && viewAt < total ? viewAt : null;

  // ← and → step through the game, Esc returns to it. The board's own arrow
  // keys (keyboard play) and text fields keep theirs.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.shiftKey || total === 0) return;
      if ((e.target as Element).closest?.(".board, input, textarea, [role='dialog']")) return;
      const from = at ?? total;
      let next: number;
      if (e.key === "ArrowLeft") next = from - 1;
      else if (e.key === "ArrowRight") next = from + 1;
      else if (e.key === "Escape" && at !== null) next = total;
      else return;
      if (next < 0) return;
      e.preventDefault();
      setViewAt(next >= total ? null : next);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [at, total]);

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
          New Game
        </Link>
      </main>
    );
  }
  if (!g.state) {
    return <main className="empty" aria-busy="true" />;
  }

  const s = g.state;
  const me = g.myColor;
  const name = (c: Color) => playerName(s, c);
  // Opponent on top, you at the bottom; spectators see White on top.
  const bottom: Color = me ?? "black";
  const top: Color = bottom === "black" ? "white" : "black";

  const reviewing = at !== null;
  let mode: BoardMode = "view";
  if (me && s.status === "active" && s.toMove === me && !g.pending) mode = "play";
  if (me && s.status === "scoring") mode = "score";
  if (reviewing) mode = "view";

  const canAct = me !== null && s.status === "active";
  const askedOfMe = canAct && s.undoRequest !== null && s.undoRequest !== me;

  return (
    <div className="game-shell">
      <header className="topbar">
        <div className="topbar__inner">
          <Link to="/" className="wordmark" aria-label="Go, home">
            <span className="wordmark__stones" aria-hidden="true">
              <span className="stone-chip stone-chip--black" />
              <span className="stone-chip stone-chip--white" />
            </span>
            Go
          </Link>
          <span className="topbar__title">
            {s.size} × {s.size}
          </span>
          <div className="topbar__meta">
            <ConnectionPill connection={g.connection} />
            {s.status !== "waiting" && <CopyLinkButton />}
          </div>
        </div>
      </header>

      <main className="game">
        <div className="game__board">
          <Board
            state={reviewing ? reviewState(s, at) : s}
            mode={mode}
            myColor={me}
            onPlay={g.play}
            onToggleDead={g.toggleDead}
          />
          {reviewing && (
            <div className="review-bar" role="status">
              <span>{at === 0 ? "Start of game" : `Move ${at} of ${total}`}</span>
              <button className="button button--small button--primary" onClick={() => setViewAt(null)}>
                Back to Game
              </button>
            </div>
          )}
          {s.status === "finished" && !resultClosed && !reviewing && (
            <ResultCard state={s} me={me} onClose={() => setResultClosed(true)} />
          )}
        </div>

        <aside className="rail" aria-label="Game controls">
          <section className="card match" aria-label="Players">
            <PlayerPlate color={top} state={s} isMe={me === top} />
            <PlayerPlate color={bottom} state={s} isMe={me === bottom} />
          </section>

          <section className="card turn" aria-label="This turn">
            <div className="turn__head">
              <p className={`status${s.status === "finished" ? " status--result" : ""}`} aria-live="polite">
                {statusLine(s, me)}
              </p>
              {s.moveNumber > 0 && <span className="move-count">Move {s.moveNumber}</span>}
            </div>
            {s.status === "active" && s.lastMove?.kind === "play" && s.lastMove.point && (
              <p className="last-played">
                <span className={`stone-chip stone-chip--${s.lastMove.color}`} aria-hidden="true" />
                {s.lastMove.color === me ? "You" : name(s.lastMove.color)} played{" "}
                {pointLabel(s.lastMove.point, s.size)}
              </p>
            )}
            {hints(s, me).map((h) => (
              <p key={h.text} className={`hint hint--${h.tone}`}>
                {h.text}
              </p>
            ))}

            {s.status === "waiting" && me && <InviteLink />}
            {s.status === "waiting" && !me && <JoinForm seat={openSeat(s)} onJoin={g.join} />}

            {askedOfMe && (
              <div className="undo-prompt" role="alert">
                <p>
                  {name(s.undoRequest!)} asks to undo their last move. Playing a move declines.
                </p>
                <div className="actions">
                  <button
                    className="button button--primary"
                    onClick={() => g.answerUndo(true)}
                    disabled={g.pending}
                  >
                    Allow Undo
                  </button>
                  <button className="button" onClick={() => g.answerUndo(false)} disabled={g.pending}>
                    Decline
                  </button>
                </div>
              </div>
            )}

            {canAct && !askedOfMe && (
              <div className="actions">
                <button
                  className="button"
                  onClick={g.pass}
                  disabled={s.toMove !== me || g.pending}
                >
                  Pass
                </button>
                <button
                  className="button"
                  onClick={g.requestUndo}
                  disabled={s.canUndo !== me || g.pending}
                  title="Take back your last move, if your opponent agrees"
                >
                  {s.undoRequest === me ? "Undo Asked" : "Undo"}
                </button>
                <button
                  className="button button--quiet button--destructive"
                  onClick={() => setConfirmResign(true)}
                >
                  Resign
                </button>
              </div>
            )}

            {(s.status === "scoring" || (s.endReason === "score" && resultClosed)) && (
              <ScorePanel state={s} />
            )}

            {s.status === "scoring" && me && (
              <div className="actions">
                <button
                  className="button button--primary"
                  onClick={g.accept}
                  disabled={s.accepted[me] || g.pending}
                >
                  {s.accepted[me] ? "Accepted" : "Accept Count"}
                </button>
                <button className="button button--quiet" onClick={g.resume} disabled={g.pending}>
                  Resume Play
                </button>
              </div>
            )}

            {s.status === "finished" && resultClosed && (
              <div className="actions">
                <Link className="button button--primary" to="/">
                  New Game
                </Link>
                <button className="button button--quiet" onClick={() => setResultClosed(false)}>
                  Show Result
                </button>
              </div>
            )}

            {g.error && (
              <p className="notice" role="alert">
                {g.error}
              </p>
            )}
          </section>

          <MoveList state={s} me={me} viewAt={at} onView={setViewAt} />

          <section className="card details" aria-label="Game details">
            <dl className="details__list">
              <div>
                <dt>Board</dt>
                <dd>
                  {s.size} × {s.size}
                </dd>
              </div>
              <div>
                <dt>Komi</dt>
                <dd title="Points White receives for moving second">White +{s.komi}</dd>
              </div>
              <div>
                <dt>Game record</dt>
                <dd>
                  <a className="details__link" href={api.sgfUrl(s.id)} download>
                    Download SGF
                  </a>
                </dd>
              </div>
            </dl>
          </section>
        </aside>
      </main>

      <ConfirmDialog
        open={confirmResign && canAct}
        title="Resign this game?"
        confirmLabel="Resign"
        onCancel={() => setConfirmResign(false)}
        onConfirm={() => {
          setConfirmResign(false);
          g.resign();
        }}
      />
    </div>
  );
}
