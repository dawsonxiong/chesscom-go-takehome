import { useEffect, useRef } from "react";
import { Link } from "react-router";
import type { Color, GameState } from "../api";

const name = (c: Color) => (c === "black" ? "Black" : "White");

type Props = {
  state: GameState;
  me: Color | null;
  onClose: () => void;
};

/** The end-of-game moment, laid over the final position. */
export function ResultCard({ state: s, me, onClose }: Props) {
  const primary = useRef<HTMLAnchorElement>(null);
  useEffect(() => primary.current?.focus(), []);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const winner = s.winner ?? null;
  let loser: Color | null = null;
  if (winner) loser = winner === "black" ? "white" : "black";

  let headline = "A draw";
  if (winner && me) headline = winner === me ? "You win" : "You lose";
  else if (winner) headline = `${name(winner)} wins`;

  let how = "Both sides finished level.";
  if (s.endReason === "resign" && loser) {
    how = me === loser ? "You resigned." : `${name(loser)} resigned.`;
  } else if (winner && s.result) {
    const margin = s.result.split("+")[1];
    const pts = `${margin} ${margin === "1" ? "point" : "points"}`;
    how = me ? `${name(winner)} by ${pts}.` : `By ${pts}.`;
  }

  const score = s.endReason === "score" ? s.score : undefined;

  let outcomeClass = "";
  if (winner && me) outcomeClass = winner === me ? " result__card--won" : " result__card--lost";

  return (
    <div className="result" role="dialog" aria-modal="false" aria-labelledby="result-title">
      <div className={`result__card${outcomeClass}`}>
        <div className="result__stones" aria-hidden="true">
          {winner ? (
            <span className={`stone-chip stone-chip--lg stone-chip--${winner}`} />
          ) : (
            <>
              <span className="stone-chip stone-chip--lg stone-chip--black" />
              <span className="stone-chip stone-chip--lg stone-chip--white" />
            </>
          )}
        </div>
        <h2 id="result-title" className="result__title">
          {headline}
        </h2>
        <p className="result__how">{how}</p>

        {score && (
          <dl className="result__score">
            <div className={winner === "black" ? "result__side result__side--win" : "result__side"}>
              <dt>Black</dt>
              <dd>{score.black}</dd>
            </div>
            <div className={winner === "white" ? "result__side result__side--win" : "result__side"}>
              <dt>White</dt>
              <dd>{score.white}</dd>
            </div>
          </dl>
        )}

        <div className="result__actions">
          <Link ref={primary} className="button button--primary" to="/">
            New Game
          </Link>
          <button className="button button--quiet" onClick={onClose}>
            View Board
          </button>
        </div>
      </div>
    </div>
  );
}
