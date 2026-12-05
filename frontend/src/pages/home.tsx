import { useState } from "react";
import { useNavigate } from "react-router";
import { api, describeError, MAX_NAME_LENGTH, type ColorChoice } from "../api";
import { loadName, saveName, saveSeat } from "../seats";

const SIZES = [
  { size: 9, label: "Quick game" },
  { size: 13, label: "Medium game" },
  { size: 19, label: "Full board" },
] as const;

const SIDES: { side: ColorChoice; label: string; note: string }[] = [
  { side: "black", label: "Black", note: "Black moves first." },
  { side: "random", label: "Random", note: "Drawn at random when you start." },
  { side: "white", label: "White", note: "Your opponent moves first." },
];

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
  const [side, setSide] = useState<ColorChoice>("black");
  const [name, setName] = useState(loadName);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const navigate = useNavigate();

  const start = async () => {
    setBusy(true);
    setError(null);
    try {
      const trimmed = name.trim();
      saveName(trimmed);
      const seat = await api.create(size, side, trimmed);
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

      <div className="play-as">
        <span id="play-as-label" className="play-as__label">
          Play as
        </span>
        <div className="segmented" role="radiogroup" aria-labelledby="play-as-label">
          {SIDES.map((o) => (
            <label key={o.side} className={`segment${side === o.side ? " segment--selected" : ""}`}>
              <input
                type="radio"
                name="side"
                value={o.side}
                checked={side === o.side}
                onChange={() => setSide(o.side)}
              />
              <span className={`stone-chip stone-chip--${o.side}`} aria-hidden="true" />
              {o.label}
            </label>
          ))}
        </div>
        <p className="play-as__note">{SIDES.find((o) => o.side === side)!.note}</p>
      </div>

      <label className="name-field">
        <span className="name-field__label">Your name</span>
        <input
          className="text-field"
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && !busy && start()}
          placeholder="Optional"
          maxLength={MAX_NAME_LENGTH}
          autoComplete="nickname"
          spellCheck={false}
        />
      </label>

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
