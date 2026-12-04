import type { Color, GameState } from "../api";

type Props = {
  color: Color;
  state: GameState;
  isMe: boolean;
};

export function PlayerPlate({ color, state, isMe }: Props) {
  const seated = state.seats[color];
  const toMove = state.status === "active" && state.toMove === color;
  const name = color === "black" ? "Black" : "White";
  const won = state.status === "finished" && state.winner === color;

  let detail = `${state.captures[color]} captured`;
  if (!seated) detail = "Waiting to join";
  else if (state.score) {
    const s = state.score;
    const total = color === "black" ? s.black : s.white;
    detail = `${total} points`;
  }

  return (
    <div className={`plate${toMove ? " plate--to-move" : ""}${won ? " plate--won" : ""}`}>
      <span className={`plate__stone plate__stone--${color}`} aria-hidden="true" />
      <div className="plate__text">
        <span className="plate__name">
          {name}
          {isMe && <span className="plate__you">You</span>}
        </span>
        <span className="plate__detail">{detail}</span>
      </div>
      {toMove && <span className="plate__turn">To play</span>}
      {state.status === "scoring" && state.accepted[color] && (
        <span className="plate__turn">Accepted</span>
      )}
      {won && <span className="plate__turn">Winner</span>}
    </div>
  );
}
