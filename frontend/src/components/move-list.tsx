import { useEffect, useRef } from "react";
import { pointLabel, type Color, type GameState, type Move } from "../api";

function describe(m: Move, size: number): string {
  switch (m.kind) {
    case "play":
      return m.point ? pointLabel(m.point, size) : "Play";
    case "pass":
      return "Pass";
    case "resign":
      return "Resigned";
    case "resume":
      return "Resumed play";
  }
}

function who(c: Color, me: Color | null): string {
  if (c === me) return "You";
  return c === "black" ? "Black" : "White";
}

/** The game so far, newest at the bottom, kept scrolled to the latest move. */
export function MoveList({ state, me }: { state: GameState; me: Color | null }) {
  const scroller = useRef<HTMLOListElement>(null);
  const count = state.moves.length;

  useEffect(() => {
    const el = scroller.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [count]);

  return (
    <section className="card moves" aria-label="Moves">
      <h2 className="moves__title">Moves</h2>
      {count === 0 ? (
        <p className="moves__empty">No moves yet</p>
      ) : (
        <ol className="moves__list" ref={scroller}>
          {state.moves.map((m, i) => (
            <li
              key={i}
              className={`moves__row${i === count - 1 ? " moves__row--latest" : ""}`}
              aria-current={i === count - 1 ? "step" : undefined}
            >
              <span className="moves__number">{i + 1}</span>
              <span className={`stone-chip stone-chip--${m.color}`} aria-hidden="true" />
              <span className="moves__who">{who(m.color, me)}</span>
              <span className="moves__what">{describe(m, state.size)}</span>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
