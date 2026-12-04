import { useState } from "react";
import { useNavigate } from "react-router";
import { api, describeError } from "../api";
import { saveSeat } from "../seats";

const SIZES = [
  { size: 9, label: "Quick game" },
  { size: 13, label: "Medium game" },
  { size: 19, label: "Full board" },
] as const;

/** A miniature grid so players choose a board by seeing it. */
function MiniBoard({ size }: { size: number }) {
  const step = 100 / (size + 1);
  const lines = Array.from({ length: size }, (_, i) => step * (i + 1));
  return (
    <svg className="mini-board" viewBox="0 0 100 100" aria-hidden="true">
      <rect width="100" height="100" rx="4" className="mini-board__wood" />
      {lines.map((v) => (
        <g key={v} className="mini-board__line">
          <line x1={step} y1={v} x2={100 - step} y2={v} />
          <line x1={v} y1={step} x2={v} y2={100 - step} />
        </g>
      ))}
    </svg>
  );
}

export function Home() {
  const [size, setSize] = useState(9);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const navigate = useNavigate();

  const start = async () => {
    setBusy(true);
    setError(null);
    try {
      const seat = await api.create(size);
      saveSeat(seat.state.id, { color: seat.color, token: seat.token });
      navigate(`/g/${seat.state.id}`);
    } catch (err) {
      setError(describeError(err));
      setBusy(false);
    }
  };

  return (
    <main className="home">
      <h1 className="home__title">Play Go with a friend</h1>
      <p className="home__lede">
        Start a game, send the link, and play in real time. No account needed. You play Black and
        move first.
      </p>

      <fieldset className="sizes">
        <legend className="sizes__legend">Board size</legend>
        {SIZES.map((s) => (
          <label key={s.size} className={`size${size === s.size ? " size--selected" : ""}`}>
            <input
              type="radio"
              name="size"
              value={s.size}
              checked={size === s.size}
              onChange={() => setSize(s.size)}
            />
            <MiniBoard size={s.size} />
            <span className="size__name">
              {s.size} × {s.size}
            </span>
            <span className="size__label">{s.label}</span>
          </label>
        ))}
      </fieldset>

      <button className="button button--primary home__start" onClick={start} disabled={busy}>
        {busy ? "Starting…" : "Start game"}
      </button>
      {error && (
        <p className="home__error" role="alert">
          {error}
        </p>
      )}
    </main>
  );
}
