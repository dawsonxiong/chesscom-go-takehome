import { playerName, type Color, type GameState } from "../api";

/** Area-score breakdown shown while counting and after a scored finish. */
export function ScorePanel({ state }: { state: GameState }) {
  const s = state.score;
  if (!s) return null;

  const rows: { color: Color; stones: number; territory: number; komi: number; total: number }[] = [
    { color: "black", stones: s.blackStones, territory: s.blackTerritory, komi: 0, total: s.black },
    { color: "white", stones: s.whiteStones, territory: s.whiteTerritory, komi: s.komi, total: s.white },
  ];

  return (
    <table className="score">
      <caption className="score__caption">Area count</caption>
      <thead>
        <tr>
          <th scope="col">
            <span className="visually-hidden">Player</span>
          </th>
          <th scope="col">Stones</th>
          <th scope="col">Territory</th>
          <th scope="col">Komi</th>
          <th scope="col">Total</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((r) => (
          <tr key={r.color}>
            <th scope="row">
              <span className={`score__stone stone-chip stone-chip--${r.color}`} aria-hidden="true" />
              <span className="score__name">{playerName(state, r.color)}</span>
            </th>
            <td>{r.stones}</td>
            <td>{r.territory}</td>
            <td>{r.komi || "–"}</td>
            <td className="score__total">{r.total}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
