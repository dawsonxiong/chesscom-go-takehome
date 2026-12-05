import type { GameState, Move } from "./api";

/**
 * The board after the first `k` moves. The client does not know the rules
 * (DECISIONS.md D15): each play carries the stones it captured, so stepping
 * through a game is just placing and removing what the server reported.
 */
export function positionAt(moves: Move[], size: number, k: number): string[] {
  const grid = Array.from({ length: size }, () => Array<string>(size).fill("."));
  for (const m of moves.slice(0, k)) {
    if (m.kind !== "play" || !m.point) continue;
    grid[m.point.y][m.point.x] = m.color === "black" ? "b" : "w";
    for (const p of m.captured ?? []) grid[p.y][p.x] = ".";
  }
  return grid.map((row) => row.join(""));
}

/** A read-only snapshot of the game as it stood after move `k`. */
export function reviewState(s: GameState, k: number): GameState {
  return {
    ...s,
    board: positionAt(s.moves, s.size, k),
    moveNumber: k,
    lastMove: s.moves[k - 1] ?? null,
    illegal: [],
    dead: [],
    score: null,
  };
}
