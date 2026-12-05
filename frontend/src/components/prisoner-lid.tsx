import { useEffect, useRef } from "react";
import type { Color } from "../api";

/** Most stones drawn; past this the lid is full and the count says the rest. */
const MAX_DRAWN = 60;
const GOLDEN = Math.PI * (3 - Math.sqrt(5));

/** Cheap deterministic noise so each stone keeps its spot across renders. */
function noise(i: number, salt: number) {
  const v = Math.sin(i * 12.9898 + salt * 78.233) * 43758.5453;
  return v - Math.floor(v);
}

/**
 * Stone positions as percentages of the lid, scattered like stones tossed into
 * a real lid. A second layer sits on top of the first once the bottom is covered.
 */
function spot(i: number) {
  const perLayer = 28;
  const layer = Math.floor(i / perLayer);
  // A Halton sequence spreads even the first few stones across the whole lid
  // instead of piling them in the middle, and later ones fill the gaps.
  const n = (i % perLayer) + 1 + layer * 7;
  const r = 31 * Math.sqrt(halton(n, 2));
  const a = 2 * Math.PI * halton(n, 3) + GOLDEN * layer;
  const jx = (noise(i, 1) - 0.5) * 3;
  const jy = (noise(i, 2) - 0.5) * 3;
  return {
    left: 50 + r * Math.cos(a) + jx,
    top: 50 + r * Math.sin(a) + jy,
    layer,
  };
}

function halton(index: number, base: number) {
  let f = 1;
  let r = 0;
  for (let i = index; i > 0; i = Math.floor(i / base)) {
    f /= base;
    r += f * (i % base);
  }
  return r;
}

type Props = {
  /** Colour of the stones in the lid: the opponent's prisoners. */
  stones: Color;
  count: number;
};

/**
 * The upturned bowl lid where a player keeps the stones they have captured.
 */
export function PrisonerLid({ stones, count }: Props) {
  // Stones added since the last render drop in; ones already there stay put.
  const seen = useRef(count);
  const firstNew = seen.current;
  useEffect(() => {
    seen.current = count;
  }, [count]);

  const drawn = Math.min(count, MAX_DRAWN);
  return (
    <div
      className={count === 0 ? "lid lid--empty" : "lid"}
      role="img"
      aria-label={`${count} ${stones} ${count === 1 ? "stone" : "stones"} captured`}
    >
      {Array.from({ length: drawn }, (_, i) => {
        const p = spot(i);
        return (
          <span
            key={i}
            className={`lid__stone lid__stone--${stones}${i >= firstNew ? " lid__stone--new" : ""}`}
            style={{
              left: `${p.left}%`,
              top: `${p.top}%`,
              zIndex: p.layer + 1,
              animationDelay: i >= firstNew ? `${(i - firstNew) * 60}ms` : undefined,
            }}
          />
        );
      })}
    </div>
  );
}
