import type { Color } from "./api";

// Seat tokens live in localStorage, keyed by game id (DECISIONS.md D6). The
// token is the only credential: whoever holds it plays that color.

type StoredSeat = { color: Color; token: string };
const key = (id: string) => `gogame.seat.${id}`;

export function loadSeat(id: string): StoredSeat | null {
  try {
    const raw = localStorage.getItem(key(id));
    return raw ? (JSON.parse(raw) as StoredSeat) : null;
  } catch {
    return null;
  }
}

export function saveSeat(id: string, seat: StoredSeat): void {
  localStorage.setItem(key(id), JSON.stringify(seat));
}
