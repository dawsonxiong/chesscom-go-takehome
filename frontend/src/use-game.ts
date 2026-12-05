import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError, describeError, type Color, type GameState, type Point } from "./api";
import { loadSeat, saveName, saveSeat } from "./seats";

export type Connection = "connecting" | "live" | "reconnecting";

/**
 * Everything the game page needs: the server's latest state (pushed over SSE),
 * this browser's seat, and actions. The server is authoritative, so actions
 * never update the board optimistically; they apply the state the server
 * returns, which is the same snapshot every other viewer receives.
 */
export function useGame(id: string) {
  const [state, setState] = useState<GameState | null>(null);
  const [seat, setSeat] = useState(() => loadSeat(id));
  const [connection, setConnection] = useState<Connection>("connecting");
  const [notFound, setNotFound] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const errorTimer = useRef<number | undefined>(undefined);

  // Accept a snapshot unless it is older than the one we have (a POST
  // response and an SSE event for the same change can arrive in either order).
  // Compared by version, not moveNumber: an undo lowers the move number.
  const apply = useCallback((next: GameState) => {
    setState((cur) => (cur && next.version < cur.version ? cur : next));
  }, []);

  const flash = useCallback((err: unknown) => {
    setError(describeError(err));
    window.clearTimeout(errorTimer.current);
    errorTimer.current = window.setTimeout(() => setError(null), 4000);
  }, []);

  useEffect(() => {
    setSeat(loadSeat(id));
    let es: EventSource | null = null;
    let cancelled = false;

    // A plain GET first distinguishes "no such game" (EventSource would just
    // retry forever) and paints the board before the stream opens.
    api
      .get(id)
      .then((s) => {
        if (cancelled) return;
        apply(s);
        es = new EventSource(api.eventsUrl(id));
        es.addEventListener("open", () => setConnection("live"));
        es.addEventListener("error", () => setConnection("reconnecting"));
        es.addEventListener("state", (e) => apply(JSON.parse((e as MessageEvent).data)));
      })
      .catch((err) => {
        if (cancelled) return;
        if (err instanceof ApiError && err.status === 404) setNotFound(true);
        else flash(err);
      });

    return () => {
      cancelled = true;
      es?.close();
    };
  }, [id, apply, flash]);

  // Wrap a server call: one in flight at a time, errors become a message, and
  // a "stale" rejection refetches so the player sees the current board.
  const run = useCallback(
    async (fn: () => Promise<GameState>) => {
      if (pending) return;
      setPending(true);
      try {
        apply(await fn());
        setError(null);
      } catch (err) {
        flash(err);
        if (err instanceof ApiError && err.code === "stale") apply(await api.get(id));
      } finally {
        setPending(false);
      }
    },
    [pending, apply, flash, id],
  );

  const token = seat?.token ?? "";
  const moveNumber = state?.moveNumber ?? 0;

  const join = useCallback(async (name: string) => {
    try {
      const s = await api.join(id, name.trim());
      saveName(name.trim());
      saveSeat(id, { color: s.color, token: s.token });
      setSeat({ color: s.color, token: s.token });
      apply(s.state);
    } catch (err) {
      flash(err);
    }
  }, [id, apply, flash]);

  return {
    state,
    myColor: (seat?.color ?? null) as Color | null,
    connection,
    notFound,
    error,
    pending,
    join,
    play: (p: Point) => run(() => api.play(id, token, p, moveNumber)),
    pass: () => run(() => api.pass(id, token, moveNumber)),
    resign: () => run(() => api.resign(id, token)),
    toggleDead: (p: Point) => run(() => api.toggleDead(id, token, p)),
    accept: () => run(() => api.accept(id, token)),
    resume: () => run(() => api.resume(id, token)),
    requestUndo: () => run(() => api.requestUndo(id, token)),
    answerUndo: (accept: boolean) => run(() => api.answerUndo(id, token, accept)),
  };
}
