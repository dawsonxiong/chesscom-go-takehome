import { useMemo, useState } from "react";
import { columnLabel, pointLabel, type Color, type GameState, type Point } from "../api";

const CELL = 40;
const MARGIN = 44; // room for coordinate labels
const STONE_R = CELL * 0.48;

export type BoardMode = "play" | "score" | "view";

type Props = {
  state: GameState;
  mode: BoardMode;
  /** Color whose ghost stone previews on hover in play mode. */
  myColor: Color | null;
  onPlay?: (p: Point) => void;
  onToggleDead?: (p: Point) => void;
};

/** Traditional star points (hoshi) for the supported sizes. */
function starPoints(size: number): Point[] {
  const lines: Record<number, number[]> = { 9: [2, 4, 6], 13: [3, 6, 9], 19: [3, 9, 15] };
  const l = lines[size] ?? [];
  const pts: Point[] = [];
  for (const y of l) for (const x of l) pts.push({ x, y });
  // On 9×9 only the centre and the four 3-3 points are marked.
  return size === 9 ? pts.filter((p) => (p.x === 4) === (p.y === 4)) : pts;
}

const pos = (i: number) => MARGIN + i * CELL;
const key = (p: Point) => `${p.x},${p.y}`;

export function Board({ state, mode, myColor, onPlay, onToggleDead }: Props) {
  const { size, board } = state;
  const extent = 2 * MARGIN + (size - 1) * CELL;
  const [hover, setHover] = useState<Point | null>(null);

  const illegal = useMemo(
    () => new Map(state.illegal.map((i) => [key(i.point), i.reason])),
    [state.illegal],
  );
  const dead = useMemo(() => new Set(state.dead.map(key)), [state.dead]);

  const cell = (p: Point) => board[p.y][p.x];
  const last = state.lastMove?.kind === "play" ? state.lastMove.point : undefined;

  const hoverIsPlayable =
    mode === "play" && hover !== null && cell(hover) === "." && !illegal.has(key(hover));

  const handleClick = (p: Point) => {
    if (mode === "play" && cell(p) === "." && !illegal.has(key(p))) onPlay?.(p);
    if (mode === "score" && cell(p) !== ".") onToggleDead?.(p);
  };

  const points: Point[] = [];
  for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) points.push({ x, y });

  return (
    <svg
      className={`board board--${mode}`}
      viewBox={`0 0 ${extent} ${extent}`}
      role="img"
      aria-label={`${size} by ${size} Go board`}
      onMouseLeave={() => setHover(null)}
    >
      <defs>
        <radialGradient id="stone-black" cx="35%" cy="30%" r="75%">
          <stop offset="0%" stopColor="#5b6163" />
          <stop offset="45%" stopColor="#24282a" />
          <stop offset="100%" stopColor="#0e1011" />
        </radialGradient>
        <radialGradient id="stone-white" cx="35%" cy="30%" r="80%">
          <stop offset="0%" stopColor="#ffffff" />
          <stop offset="70%" stopColor="#ecebe4" />
          <stop offset="100%" stopColor="#c9c6ba" />
        </radialGradient>
        <linearGradient id="wood" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="var(--kaya-light)" />
          <stop offset="100%" stopColor="var(--kaya-dark)" />
        </linearGradient>
      </defs>

      <rect className="board__wood" width={extent} height={extent} rx={6} fill="url(#wood)" />

      {/* Coordinates */}
      <g className="board__coords" aria-hidden="true">
        {Array.from({ length: size }, (_, i) => (
          <g key={i}>
            <text x={pos(i)} y={MARGIN / 2} dominantBaseline="central">{columnLabel(i)}</text>
            <text x={pos(i)} y={extent - MARGIN / 2} dominantBaseline="central">{columnLabel(i)}</text>
            <text x={MARGIN / 2} y={pos(i)} dominantBaseline="central">{size - i}</text>
            <text x={extent - MARGIN / 2} y={pos(i)} dominantBaseline="central">{size - i}</text>
          </g>
        ))}
      </g>

      {/* Grid */}
      <g className="board__grid" aria-hidden="true">
        {Array.from({ length: size }, (_, i) => {
          const edge = i === 0 || i === size - 1;
          return (
            <g key={i} className={edge ? "board__line board__line--edge" : "board__line"}>
              <line x1={pos(0)} y1={pos(i)} x2={pos(size - 1)} y2={pos(i)} />
              <line x1={pos(i)} y1={pos(0)} x2={pos(i)} y2={pos(size - 1)} />
            </g>
          );
        })}
        {starPoints(size).map((p) => (
          <circle key={key(p)} className="board__star" cx={pos(p.x)} cy={pos(p.y)} r={3.6} />
        ))}
      </g>

      {/* Territory (scoring phase and scored result) */}
      {state.score && (
        <g className="board__territory" aria-hidden="true">
          {points.map((p) => {
            const owner = state.score!.ownership[p.y][p.x];
            const occupiedAlive = cell(p) !== "." && !dead.has(key(p));
            if (owner === "." || occupiedAlive) return null;
            const s = CELL * 0.26;
            return (
              <rect
                key={key(p)}
                className={`territory territory--${owner === "b" ? "black" : "white"}`}
                x={pos(p.x) - s / 2}
                y={pos(p.y) - s / 2}
                width={s}
                height={s}
                rx={1.5}
              />
            );
          })}
        </g>
      )}

      {/* Stones */}
      <g className="board__stones">
        {points.map((p) => {
          const c = cell(p);
          if (c === ".") return null;
          const color = c === "b" ? "black" : "white";
          const isDead = dead.has(key(p));
          return (
            <circle
              key={`${key(p)}-${c}`}
              className={`stone stone--${color}${isDead ? " stone--dead" : ""}`}
              cx={pos(p.x)}
              cy={pos(p.y)}
              r={STONE_R}
              fill={`url(#stone-${color})`}
            />
          );
        })}
      </g>

      {/* Last-move marker */}
      {last && (
        <circle
          className={`last-move last-move--on-${board[last.y][last.x] === "b" ? "black" : "white"}`}
          cx={pos(last.x)}
          cy={pos(last.y)}
          r={STONE_R * 0.42}
          aria-hidden="true"
        />
      )}

      {/* Ghost stone preview */}
      {hoverIsPlayable && myColor && hover && (
        <circle
          className={`ghost ghost--${myColor}`}
          cx={pos(hover.x)}
          cy={pos(hover.y)}
          r={STONE_R}
          fill={`url(#stone-${myColor})`}
          aria-hidden="true"
        />
      )}

      {/* Hit targets */}
      {mode !== "view" && (
        <g className="board__hits">
          {points.map((p) => (
            <rect
              key={key(p)}
              x={pos(p.x) - CELL / 2}
              y={pos(p.y) - CELL / 2}
              width={CELL}
              height={CELL}
              fill="transparent"
              aria-label={pointLabel(p, size)}
              onMouseEnter={() => setHover(p)}
              onClick={() => handleClick(p)}
            />
          ))}
        </g>
      )}
    </svg>
  );
}
