// Types and calls for the Go API. Shapes mirror backend/internal/api/state.go.

export type Color = "black" | "white";
export type Status = "waiting" | "active" | "scoring" | "finished";
export type Point = { x: number; y: number };

export type Move = {
  color: Color;
  kind: "play" | "pass" | "resign" | "resume";
  point?: Point;
  captured?: Point[]; // stones this play removed
};

export type GameState = {
  id: string;
  size: number;
  komi: number;
  status: Status;
  toMove: Color;
  moveNumber: number;
  version: number; // only ever increases (unlike moveNumber, which an undo lowers)
  board: string[]; // rows of '.', 'b', 'w'
  lastMove: Move | null;
  moves: Move[]; // the full log, oldest first
  captures: Record<Color, number>;
  illegal: { point: Point; reason: "ko" | "suicide" }[];
  seats: Record<Color, boolean>;
  names: Record<Color, string | null>; // null when the player gave no name
  dead: Point[];
  accepted: Record<Color, boolean>;
  score: {
    black: number;
    white: number;
    blackStones: number;
    blackTerritory: number;
    whiteStones: number;
    whiteTerritory: number;
    komi: number;
    ownership: string[];
  } | null;
  winner?: Color;
  result?: string;
  endReason?: "score" | "resign";
  canUndo: Color | null; // who may ask to take back their move right now
  undoRequest: Color | null; // who is waiting for an answer
  undoDeclined: boolean; // the latest move's request was declined
};

export type Seat = { color: Color; token: string; state: GameState };
/** What the creator asks for; the server makes the random draw. */
export type ColorChoice = Color | "random";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

async function call<T>(method: string, path: string, token?: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (token) headers["Authorization"] = `Bearer ${token}`;
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "network", "Can't reach the server. Check your connection.");
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(res.status, data?.error?.code ?? "unknown", data?.error?.message ?? res.statusText);
  }
  return data as T;
}

export const api = {
  create: (size: number, color: ColorChoice, name: string) =>
    call<Seat>("POST", "/api/games", undefined, { size, color, name }),
  get: (id: string) => call<GameState>("GET", `/api/games/${id}`),
  join: (id: string, name: string) => call<Seat>("POST", `/api/games/${id}/join`, undefined, { name }),
  play: (id: string, token: string, p: Point, moveNumber: number) =>
    call<GameState>("POST", `/api/games/${id}/moves`, token, { kind: "play", ...p, moveNumber }),
  pass: (id: string, token: string, moveNumber: number) =>
    call<GameState>("POST", `/api/games/${id}/moves`, token, { kind: "pass", moveNumber }),
  resign: (id: string, token: string) =>
    call<GameState>("POST", `/api/games/${id}/moves`, token, { kind: "resign", moveNumber: 0 }),
  toggleDead: (id: string, token: string, p: Point) =>
    call<GameState>("POST", `/api/games/${id}/dead`, token, p),
  accept: (id: string, token: string) => call<GameState>("POST", `/api/games/${id}/accept`, token),
  resume: (id: string, token: string) => call<GameState>("POST", `/api/games/${id}/resume`, token),
  requestUndo: (id: string, token: string) => call<GameState>("POST", `/api/games/${id}/undo`, token),
  answerUndo: (id: string, token: string, accept: boolean) =>
    call<GameState>("POST", `/api/games/${id}/undo/${accept ? "accept" : "decline"}`, token),
  eventsUrl: (id: string) => `/api/games/${id}/events`,
  sgfUrl: (id: string) => `/api/games/${id}/sgf`,
};

/** Human-readable explanation for an API error code. */
export function describeError(err: unknown): string {
  if (!(err instanceof ApiError)) return "Something went wrong. Try again.";
  switch (err.code) {
    case "ko":
      return "Ko: you can't recreate an earlier board position. Play elsewhere first.";
    case "suicide":
      return "That stone would have no liberties.";
    case "occupied":
      return "That point is already taken.";
    case "not_your_turn":
      return "It's your opponent's turn.";
    case "stale":
      return "The board changed. It's up to date now; try again.";
    case "waiting_for_opponent":
      return "Waiting for an opponent to join.";
    case "game_not_active":
      return "The game isn't in play.";
    case "seat_taken":
      return "Both seats are already taken. You're watching.";
    case "unauthorized":
      return "This browser doesn't hold a seat in this game.";
    case "not_found":
      return "This game doesn't exist.";
    case "nothing_to_undo":
      return "You can only undo your own last move, before your opponent replies.";
    case "undo_pending":
      return "Your undo request is waiting for an answer.";
    case "undo_declined":
      return "Your opponent declined to undo this move.";
    case "no_undo_request":
      return "That undo request is no longer open.";
    default:
      return err.message;
  }
}

/** Board-edge label for a column, skipping "I" as is traditional. */
export function columnLabel(x: number): string {
  return "ABCDEFGHJKLMNOPQRST"[x];
}

/** Human coordinate, e.g. "D4" (rows count up from the bottom). */
/** Matches the server's limit (VARCHAR(24)). */
export const MAX_NAME_LENGTH = 24;

export const colorName = (c: Color) => (c === "black" ? "Black" : "White");

/** What to call a player: their name if they gave one, else their colour. */
export function playerName(s: GameState, c: Color): string {
  return s.names[c] ?? colorName(c);
}

export function pointLabel(p: Point, size: number): string {
  return `${columnLabel(p.x)}${size - p.y}`;
}
