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
      <rect width="100" height="100" rx="3" className="mini-board__wood" />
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
      <span className="home__mark" aria-hidden="true">
        <span className="stone-chip stone-chip--black" />
        <span className="stone-chip stone-chip--white" />
      </span>
      <h1 className="home__title">Play Go with a friend</h1>

      <fieldset className="sizes">
        <legend className="sizes__legend visually-hidden">Board size</legend>
        {SIZES.map((s) => (
          <label key={s.size} className={`size${size === s.size ? " size--selected" : ""}`}>
            <input
              type="radio"
              name="size"
              value={s.size}
              checked={size === s.size}
              onChange={() => setSize(s.size)}
            />
            <span className="size__check" aria-hidden="true">
              <svg viewBox="0 0 12 12">
                <path d="M2.5 6.2 5 8.6l4.5-5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </span>
            <MiniBoard size={s.size} />
            <span className="size__name">
              {s.size} × {s.size}
            </span>
            <span className="size__label">{s.label}</span>
          </label>
        ))}
      </fieldset>

      <button className="button button--primary button--large home__start" onClick={start} disabled={busy}>
        {busy ? "Starting…" : "Start Game"}
      </button>
      {error && (
        <p className="home__error" role="alert">
          {error}
        </p>
      )}
    </main>
  );
}
