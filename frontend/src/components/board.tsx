import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type KeyboardEvent } from "react";
import { columnLabel, pointLabel, type Color, type GameState, type Point } from "../api";

const CELL = 40;
const STONE_R = CELL * 0.48;

/**
 * Board geometry for one size. The coordinate band is a fixed share of the
 * whole board, so labels and the wood border look the same on screen whether
 * the grid is 9×9 or 19×19; only the half-stone clearance scales with cells.
 */
function geometry(size: number, compact: boolean) {
  // Coordinate band, as a share of the board width. A phone-sized board gets a
  // wider band so the labels stay legible (about 11px) instead of shrinking.
  const BAND = compact ? 0.055 : 0.042;
  const clear = STONE_R + 3; // edge stones never touch the labels
  const extent = ((size - 1) * CELL + 2 * clear) / (1 - 2 * BAND);
  const band = BAND * extent;
  return {
    extent,
    margin: clear + band,
    label: band * 0.55, // label centre, measured from the wood edge
    font: extent * (compact ? 0.031 : 0.02),
    // Matches --board-radius in styles.css, so the shadow box and the result
    // veil follow the wood's corner exactly.
    radius: extent * 0.016,
  };
}
const COMPACT = "(max-width: 520px)";
function useCompact() {
  return useSyncExternalStore(
    (onChange) => {
      const mq = window.matchMedia(COMPACT);
      mq.addEventListener("change", onChange);
      return () => mq.removeEventListener("change", onChange);
    },
    () => window.matchMedia(COMPACT).matches,
  );
}

const FADE_MS = 380;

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

const key = (p: Point) => `${p.x},${p.y}`;
const REASON_LABEL = { ko: "Ko", suicide: "No liberties" } as const;

type Fading = { p: Point; color: "black" | "white"; id: number };

/**
 * Stones that vanished since the previous snapshot because they were captured.
 * The server only sends snapshots, so the board diffs consecutive boards to
 * animate captures out instead of letting them blink away.
 */
function useCapturedStones(state: GameState): Fading[] {
  const prev = useRef<{ board: string[]; moveNumber: number } | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const [fading, setFading] = useState<Fading[]>([]);

  // The timer lives in a ref, not in the effect's cleanup: the same move
  // arrives twice (POST response, then SSE echo), and that second run must not
  // cancel the pending clear.
  useEffect(() => () => window.clearTimeout(timer.current), []);

  useEffect(() => {
    const before = prev.current;
    prev.current = { board: state.board, moveNumber: state.moveNumber };
    // Only a single new play can capture; anything else (first load, resume,
    // a reconnect that skips several moves) just renders the new board.
    if (!before || state.moveNumber !== before.moveNumber + 1 || state.lastMove?.kind !== "play") return;
    const gone: Fading[] = [];
    state.board.forEach((row, y) => {
      for (let x = 0; x < row.length; x++) {
        const was = before.board[y]?.[x];
        if (row[x] === "." && (was === "b" || was === "w")) {
          gone.push({ p: { x, y }, color: was === "b" ? "black" : "white", id: state.moveNumber });
        }
      }
    });
    if (gone.length === 0) return;
    setFading(gone);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setFading([]), FADE_MS);
  }, [state.board, state.moveNumber, state.lastMove]);

  return fading;
}

export function Board({ state, mode, myColor, onPlay, onToggleDead }: Props) {
  const { size, board } = state;
  const compact = useCompact();
  const { extent, margin, label: LABEL, font, radius } = geometry(size, compact);
  const pos = (i: number) => margin + i * CELL;
  // The cursor is driven by the mouse or, when the board has focus, the arrow keys.
  const [cursor, setCursor] = useState<Point | null>(null);
  const [keyboard, setKeyboard] = useState(false);
  const fading = useCapturedStones(state);

  const illegal = useMemo(
    () => new Map(state.illegal.map((i) => [key(i.point), i.reason])),
    [state.illegal],
  );
  const dead = useMemo(() => new Set(state.dead.map(key)), [state.dead]);

  const cell = (p: Point) => board[p.y][p.x];
  const last = state.lastMove?.kind === "play" ? state.lastMove.point : undefined;
  const interactive = mode !== "view";

  const cursorEmpty = cursor !== null && cell(cursor) === ".";
  const cursorIllegal = mode === "play" && cursor !== null && cursorEmpty ? illegal.get(key(cursor)) : undefined;
  const showGhost = mode === "play" && cursorEmpty && !cursorIllegal && myColor !== null;
  const showStoneRing = mode === "score" && cursor !== null && !cursorEmpty;

  const activate = (p: Point) => {
    if (mode === "play" && cell(p) === "." && !illegal.has(key(p))) onPlay?.(p);
    if (mode === "score" && cell(p) !== ".") onToggleDead?.(p);
  };

  const onKeyDown = (e: KeyboardEvent<SVGSVGElement>) => {
    const moves: Record<string, [number, number]> = {
      ArrowUp: [0, -1],
      ArrowDown: [0, 1],
      ArrowLeft: [-1, 0],
      ArrowRight: [1, 0],
    };
    const centre = Math.floor(size / 2);
    if (e.key in moves) {
      e.preventDefault();
      const [dx, dy] = moves[e.key];
      const from = cursor ?? { x: centre, y: centre };
      setKeyboard(true);
      setCursor({
        x: Math.min(size - 1, Math.max(0, from.x + (cursor ? dx : 0))),
        y: Math.min(size - 1, Math.max(0, from.y + (cursor ? dy : 0))),
      });
    } else if ((e.key === "Enter" || e.key === " ") && cursor) {
      e.preventDefault();
      activate(cursor);
    }
  };

  // Announce the cursor position to screen readers as it moves.
  let cursorDescription = "";
  if (cursor) {
    const c = cell(cursor);
    let what = "empty";
    if (c === "b") what = "black stone";
    if (c === "w") what = "white stone";
    if (cursorIllegal) what += `, illegal (${REASON_LABEL[cursorIllegal].toLowerCase()})`;
    cursorDescription = `${pointLabel(cursor, size)}, ${what}`;
  }

  const points: Point[] = [];
  for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) points.push({ x, y });

  return (
    <>
      <svg
        className={`board board--${mode}${keyboard ? " board--keyboard" : ""}`}
        viewBox={`0 0 ${extent} ${extent}`}
        role={interactive ? "application" : "img"}
        aria-label={`${size} by ${size} Go board${interactive ? ". Use arrow keys to move and Enter to play." : ""}`}
        tabIndex={interactive ? 0 : undefined}
        onKeyDown={interactive ? onKeyDown : undefined}
        onMouseLeave={() => setCursor(null)}
        onMouseMove={() => keyboard && setKeyboard(false)}
        onBlur={() => keyboard && setCursor(null)}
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

        <rect className="board__wood" width={extent} height={extent} rx={radius} fill="url(#wood)" />
        {/* Edge drawn fully inside the wood, so its anti-aliasing never bleeds onto the page. */}
        <rect
          className="board__edge"
          x={1}
          y={1}
          width={extent - 2}
          height={extent - 2}
          rx={radius - 1}
          fill="none"
        />

        {/* Coordinates */}
        <g className="board__coords" aria-hidden="true" fontSize={font}>
          {Array.from({ length: size }, (_, i) => (
            <g key={i}>
              <text x={pos(i)} y={LABEL} dominantBaseline="central">{columnLabel(i)}</text>
              <text x={pos(i)} y={extent - LABEL} dominantBaseline="central">{columnLabel(i)}</text>
              <text x={LABEL} y={pos(i)} dominantBaseline="central">{size - i}</text>
              <text x={extent - LABEL} y={pos(i)} dominantBaseline="central">{size - i}</text>
            </g>
          ))}
        </g>

        {/* Grid */}
        <g className="board__grid" aria-hidden="true">
          {/* Inner lines, then the edge as one rectangle so its corners join cleanly. */}
          {Array.from({ length: size - 2 }, (_, k) => {
            const i = k + 1;
            return (
              <g key={i} className="board__line">
                <line x1={pos(0)} y1={pos(i)} x2={pos(size - 1)} y2={pos(i)} />
                <line x1={pos(i)} y1={pos(0)} x2={pos(i)} y2={pos(size - 1)} />
              </g>
            );
          })}
          <rect
            className="board__edge"
            x={pos(0)}
            y={pos(0)}
            width={pos(size - 1) - pos(0)}
            height={pos(size - 1) - pos(0)}
          />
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
        <g className="board__stones" aria-hidden="true">
          {points.map((p) => {
            const c = cell(p);
            if (c === ".") return null;
            const color = c === "b" ? "black" : "white";
            const classes = [`stone`, `stone--${color}`];
            if (dead.has(key(p))) classes.push("stone--dead");
            // Only the stone just played animates in; a page load stays still.
            if (last && last.x === p.x && last.y === p.y) classes.push("stone--fresh");
            return (
              <circle
                key={`${key(p)}-${c}`}
                className={classes.join(" ")}
                cx={pos(p.x)}
                cy={pos(p.y)}
                r={STONE_R}
                fill={`url(#stone-${color})`}
              />
            );
          })}
          {fading.map((f) => (
            <circle
              key={`fade-${f.id}-${key(f.p)}`}
              className={`stone stone--${f.color} stone--captured`}
              cx={pos(f.p.x)}
              cy={pos(f.p.y)}
              r={STONE_R}
              fill={`url(#stone-${f.color})`}
            />
          ))}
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

        {/* On your move, a ko point is marked red so the block is visible
            before you hover it. */}
        {mode === "play" &&
          state.illegal
            .filter((i) => i.reason === "ko")
            .map((i) => (
              <circle
                key={key(i.point)}
                className="ko-mark"
                cx={pos(i.point.x)}
                cy={pos(i.point.y)}
                r={STONE_R * 0.55}
                aria-hidden="true"
              />
            ))}

        {/* Cursor feedback: ghost stone, illegal-point hint, or scoring ring */}
        {showGhost && cursor && (
          <circle
            className={`ghost ghost--${myColor}`}
            cx={pos(cursor.x)}
            cy={pos(cursor.y)}
            r={STONE_R}
            fill={`url(#stone-${myColor})`}
            aria-hidden="true"
          />
        )}
        {cursorIllegal && cursor && (
          <g className="illegal-hint" aria-hidden="true">
            <circle cx={pos(cursor.x)} cy={pos(cursor.y)} r={STONE_R * 0.8} />
            <g transform={`translate(${pos(cursor.x)} ${pos(cursor.y) + (cursor.y === 0 ? CELL * 0.95 : -CELL * 0.95)})`}>
              {(() => {
                const w = 20 + REASON_LABEL[cursorIllegal].length * 7;
                return <rect x={-w / 2} y={-11} width={w} height={22} rx={11} />;
              })()}
              <text dominantBaseline="central">{REASON_LABEL[cursorIllegal]}</text>
            </g>
          </g>
        )}
        {showStoneRing && cursor && (
          <circle className="stone-ring" cx={pos(cursor.x)} cy={pos(cursor.y)} r={STONE_R + 2} aria-hidden="true" />
        )}
        {keyboard && cursor && (
          <rect
            className="key-cursor"
            x={pos(cursor.x) - CELL / 2 + 2}
            y={pos(cursor.y) - CELL / 2 + 2}
            width={CELL - 4}
            height={CELL - 4}
            rx={6}
            aria-hidden="true"
          />
        )}

        {/* Hit targets */}
        {interactive && (
          <g className="board__hits">
            {points.map((p) => (
              <rect
                key={key(p)}
                x={pos(p.x) - CELL / 2}
                y={pos(p.y) - CELL / 2}
                width={CELL}
                height={CELL}
                fill="transparent"
                onMouseEnter={() => setCursor(p)}
                onClick={() => activate(p)}
              />
            ))}
          </g>
        )}
      </svg>
      <p className="visually-hidden" aria-live="polite">
        {cursorDescription}
      </p>
    </>
  );
}
