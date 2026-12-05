import { colorName, playerName, type Color, type GameState } from "../api";
import { PrisonerLid } from "./prisoner-lid";

type Props = {
  color: Color;
  state: GameState;
  isMe: boolean;
};

const other = (c: Color): Color => (c === "black" ? "white" : "black");

export function PlayerPlate({ color, state, isMe }: Props) {
  const seated = state.seats[color];
  const toMove = state.status === "active" && state.toMove === color;
  const name = playerName(state, color);
  // A named player's colour is still worth saying to screen readers.
  const label = state.names[color] ? `${name}, ${colorName(color)}` : name;
  const won = state.status === "finished" && state.winner === color;
  const captured = state.captures[color];

  let detail: string;
  if (!seated) detail = "Waiting to join";
  else if (state.score) {
    const total = color === "black" ? state.score.black : state.score.white;
    detail = `${total} points`;
  } else {
    const mark = color === "black" ? "b" : "w";
    const onBoard = state.board.reduce((n, row) => n + row.split(mark).length - 1, 0);
    if (onBoard === 0 && captured === 0) detail = "No stones yet";
    else detail = `${onBoard} on board, ${captured} captured`;
  }

  let badge: string | null = null;
  // Your own turn is announced in the turn card; the ring around your stone is enough here.
  if (toMove && !isMe) badge = "Thinking";
  if (state.status === "scoring" && state.accepted[color]) badge = "Accepted";
  if (won) badge = "Winner";

  return (
    <section
      className={`plate${toMove ? " plate--to-move" : ""}${won ? " plate--won" : ""}${seated ? "" : " plate--empty"}`}
      aria-label={`${label}${isMe ? " (you)" : ""}`}
    >
      <div className="plate__who">
        <span className={`stone-chip stone-chip--${color}`} aria-hidden="true" />
        <div className="plate__text">
          <span className="plate__name">
            <span className="plate__label" title={name}>
              {name}
            </span>
            {isMe && <span className="plate__you">You</span>}
            {/* In the name row, so both rows keep the same height. */}
            {badge && (
              <span className={`plate__badge${toMove ? " plate__badge--live" : ""}`}>{badge}</span>
            )}
          </span>
          <span className="plate__detail">{detail}</span>
        </div>
      </div>
      <PrisonerLid stones={other(color)} count={captured} />
    </section>
  );
}
