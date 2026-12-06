import { useEffect, useState } from "react";
import { colorName, playerName, type Color, type GameState } from "../api";

const SHOW_MS = 2600;
const key = (id: string) => `gogame.announced.${id}`;

function seen(id: string): boolean {
  try {
    return localStorage.getItem(key(id)) !== null;
  } catch {
    return false;
  }
}

/**
 * A short "You play White" over the board when the game starts. It never
 * blocks the board, any click ends it early, and it plays once
 * per game: a reload or reconnect does not bring it back.
 */
export function ColorAnnounce({ state: s, me }: { state: GameState; me: Color | null }) {
  const [shown, setShown] = useState(false);
  const [text, setText] = useState("");
  // Only right at the start: someone opening an old game on a new device
  // already knows their colour.
  const starting = me !== null && s.status === "active" && s.moves.length < 2;

  useEffect(() => {
    if (!starting || seen(s.id)) return;
    try {
      localStorage.setItem(key(s.id), "1");
    } catch {
      // Private mode: it may replay on reload, which is harmless.
    }
    setShown(true);
  }, [starting, s.id]);

  // It leaves on its own, or at the first click (often Black's first move).
  useEffect(() => {
    if (!shown) return;
    const hide = () => setShown(false);
    const t = window.setTimeout(hide, SHOW_MS);
    window.addEventListener("pointerdown", hide);
    return () => {
      window.clearTimeout(t);
      window.removeEventListener("pointerdown", hide);
    };
  }, [shown]);

  const next =
    s.toMove === me ? "Your move" : `${playerName(s, s.toMove)} ${s.moves.length === 0 ? "moves first" : "to play"}`;
  const title = me ? `You play ${colorName(me)}` : "";

  // The live region stays mounted so screen readers hear the text once.
  useEffect(() => {
    if (shown) setText(`${title}. ${next}`);
  }, [shown, title, next]);

  return (
    <>
      <p className="visually-hidden" role="status">
        {text}
      </p>
      {shown && me && (
        <div className="announce" aria-hidden="true">
          <div className="announce__card">
            <span className={`stone-chip stone-chip--lg stone-chip--${me} announce__stone`} />
            <p className="announce__title">{title}</p>
            <p className="announce__next">{next}</p>
          </div>
        </div>
      )}
    </>
  );
}
