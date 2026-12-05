import { useEffect, useRef } from "react";
import { playerName, pointLabel, type Color, type GameState, type Move } from "../api";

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

function who(s: GameState, c: Color, me: Color | null): string {
  if (c === me) return "You";
  return playerName(s, c);
}

type Props = {
  state: GameState;
  me: Color | null;
  /** Moves shown on the board while reviewing, or null for the live game. */
  viewAt: number | null;
  onView: (k: number | null) => void;
};

const icons = {
  first: "M11.5 4 7.5 8l4 4M4.5 4v8",
  prev: "M10 4 6 8l4 4",
  next: "M6 4l4 4-4 4",
  last: "M4.5 4l4 4-4 4M11.5 4v8",
};

function NavButton({ icon, label, onClick, disabled }: {
  icon: keyof typeof icons;
  label: string;
  onClick: () => void;
  disabled: boolean;
}) {
  return (
    <button className="moves__nav-button" aria-label={label} title={label} onClick={onClick} disabled={disabled}>
      <svg viewBox="0 0 16 16" aria-hidden="true">
        <path d={icons[icon]} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    </button>
  );
}

/**
 * The game so far, newest at the bottom. Any move can be opened to see the
 * board as it was; the arrows (or ← and →) step through the game.
 */
export function MoveList({ state, me, viewAt, onView }: Props) {
  const scroller = useRef<HTMLOListElement>(null);
  const count = state.moves.length;
  const at = viewAt ?? count;
  // Reaching the latest move is the same as returning to the live game.
  const go = (k: number) => onView(k >= count ? null : Math.max(0, k));
  // The latest move is quietly marked in the live game; an opened move stands out.
  const rowState = (i: number) => {
    if (i !== at - 1) return "";
    return viewAt === null ? " moves__row--latest" : " moves__row--current";
  };

  useEffect(() => {
    const el = scroller.current;
    if (!el) return;
    if (viewAt === null) {
      el.scrollTop = el.scrollHeight;
      return;
    }
    el.querySelector('[aria-current="step"]')?.scrollIntoView({ block: "nearest" });
  }, [count, viewAt]);

  return (
    <section className="card moves" aria-label="Moves">
      <div className="moves__head">
        <h2 className="moves__title">Moves</h2>
        {count > 0 && (
          <div className="moves__nav">
            <NavButton icon="first" label="Start of game" onClick={() => go(0)} disabled={at === 0} />
            <NavButton icon="prev" label="Previous move" onClick={() => go(at - 1)} disabled={at === 0} />
            <NavButton icon="next" label="Next move" onClick={() => go(at + 1)} disabled={viewAt === null} />
            <NavButton icon="last" label="Latest move" onClick={() => onView(null)} disabled={viewAt === null} />
          </div>
        )}
      </div>
      {count === 0 ? (
        <p className="moves__empty">No moves yet</p>
      ) : (
        <ol className="moves__list" ref={scroller}>
          {state.moves.map((m, i) => (
            <li key={i}>
              <button
                className={`moves__row${rowState(i)}`}
                aria-current={i === at - 1 ? "step" : undefined}
                onClick={() => go(i + 1)}
              >
                <span className="moves__number">{i + 1}</span>
                <span className={`stone-chip stone-chip--${m.color}`} aria-hidden="true" />
                <span className="moves__who">{who(state, m.color, me)}</span>
                <span className="moves__what">{describe(m, state.size)}</span>
              </button>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
