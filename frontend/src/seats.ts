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

// The player's display name, remembered for their next game. Not a
// credential: it only prefills the name field.
const nameKey = "gogame.name";

export function loadName(): string {
  try {
    return localStorage.getItem(nameKey) ?? "";
  } catch {
    return "";
  }
}

export function saveName(name: string): void {
  try {
    if (name) localStorage.setItem(nameKey, name);
    else localStorage.removeItem(nameKey);
  } catch {
    // Private browsing may refuse storage; the name still goes to the server.
  }
}
