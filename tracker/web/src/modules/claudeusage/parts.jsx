/* The pieces both pages share: figure tiles, the range switch, the usage chart and the bar list. Tailwind classes from the
   Wohlig theme only, so they look the same here and inside Wohlig One. */
import { useEffect, useRef, useState } from "react";
import { MODELS, dayShort, money, num } from "./format.js";

/** A figure tile: its name, the number, and one line under it. The same card as Wohlig One's Stat, with a note. */
export const Tile = ({ label, value, note, tone }) => (
  <div className="card flex animate-rise flex-col gap-1.5 px-5 py-[18px] motion-reduce:animate-none">
    <span className="font-body text-[13px] leading-[1.3] font-bold text-ink-dim">{label}</span>
    <span className={`font-display text-[30px] leading-[1.1] font-medium tracking-[-0.01em] tabular-nums max-xs:text-[26px] ${tone === "bad" ? "text-bad" : "text-ink"}`}>{value}</span>
    {note && <span className="text-[13px] leading-[1.35] text-ink-faint">{note}</span>}
  </div>
);

/** The figure tiles in rows of four (two on tablets, one on small phones). */
export const Tiles = ({ children }) => <div className="grid grid-cols-4 gap-4 max-lg:grid-cols-2 max-xs:grid-cols-1">{children}</div>;

/** A pill switch for the time range, as Wohlig One's filters: one row of choices, the current one raised. */
export function RangeSwitch({ value, onChange, options = [7, 30, 90] }) {
  return (
    <div className="inline-flex gap-1 rounded-full bg-paper-2 p-1" role="radiogroup" aria-label="Time range">
      {options.map((n) => (
        <button key={n} type="button" role="radio" aria-checked={value === n} onClick={() => onChange(n)}
          className={`h-9 cursor-pointer rounded-full border-0 px-4 font-body text-[13.5px] leading-none font-bold transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-accent ${value === n ? "bg-surface text-accent shadow-raised" : "bg-transparent text-ink-dim hover:text-ink"}`}>
          {n} days
        </button>))}
    </div>
  );
}

/** A card with a title row and a body. */
export const Card = ({ title, note, actions, children, className = "" }) => (
  <section className={`card flex flex-col ${className}`}>
    <div className="card-h"><div className="min-w-0"><h3>{title}</h3>{note && <p className="mt-1 text-[13px] text-ink-faint">{note}</p>}</div>{actions}</div>
    {children}
  </section>
);

/** The model legend: a swatch and a name for each, so identity never rests on colour alone. */
export const Legend = () => (
  <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0 text-[13px] text-ink-dim">
    {MODELS.map((m) => <li key={m.key} className="inline-flex items-center gap-1.5"><span className="size-2.5 rounded-[3px]" style={{ background: m.color }} />{m.name}</li>)}
  </ul>
);

const niceMax = (v) => {
  if (v <= 0) return 1;
  const p = 10 ** Math.floor(Math.log10(v));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p;
  return 10 * p;
};

/** Usage value per day, stacked by model. Thin bars with a 2px gap between parts, rounded tops, a recessive grid, and a
    tooltip per day on hover or keyboard focus. The daily table below the chart is its table view. */
export function UsageChart({ days }) {
  const box = useRef(null);
  const [w, setW] = useState(800);
  const [hover, setHover] = useState(null);
  useEffect(() => {
    if (!box.current || typeof ResizeObserver === "undefined") return undefined;
    const ro = new ResizeObserver(([e]) => setW(Math.max(280, Math.round(e.contentRect.width))));
    ro.observe(box.current);
    return () => ro.disconnect();
  }, []);

  const H = 240, L = 48, R = 4, T = 10, B = 26;
  const max = niceMax(Math.max(0, ...days.map((d) => d.cost || 0)));
  const slot = (w - L - R) / days.length, bw = Math.max(2, Math.min(28, slot * 0.62)), y = (v) => T + (H - T - B) * (1 - v / max);
  const ticks = [0, max / 2, max];
  const every = Math.ceil(days.length / Math.max(2, Math.floor((w - L) / 64)));
  const empty = !days.some((d) => d.cost > 0);

  return (
    <div ref={box} className="relative px-6 pb-5 max-md:px-4">
      <svg width={w} height={H} viewBox={`0 0 ${w} ${H}`} role="img" aria-label="Usage value per day by model; the table below lists every day" className="block w-full overflow-visible">
        {ticks.map((t) => (
          <g key={t}>
            <line x1={L} x2={w} y1={y(t)} y2={y(t)} stroke="var(--line)" strokeWidth="1" />
            <text x={L - 8} y={y(t) + 4} textAnchor="end" className="fill-ink-faint font-body text-[11px] tabular-nums">{money(t)}</text>
          </g>))}
        {days.map((d, i) => {
          const x = L + i * slot + (slot - bw) / 2;
          let top = y(0);
          const parts = MODELS.map((m) => ({ ...m, v: d[m.key] || 0 })).filter((p) => p.v > 0);
          return (
            <g key={d.date} tabIndex={0} role="img" aria-label={`${dayShort(d.date)}: ${money(d.cost)}`}
              onMouseEnter={() => setHover(i)} onMouseLeave={() => setHover(null)} onFocus={() => setHover(i)} onBlur={() => setHover(null)}
              className="cursor-default outline-0 focus-visible:[&>rect:first-child]:fill-tint">
              <rect x={L + i * slot} y={T} width={slot} height={H - T - B} fill={hover === i ? "var(--tint-2)" : "transparent"} />
              {parts.map((p, j) => {
                const h = Math.max(1, (H - T - B) * (p.v / max)), gap = j ? 2 : 0;
                top -= h;
                const last = j === parts.length - 1, r = last ? Math.min(4, bw / 2, h) : 0;
                const yy = top, hh = h - gap;
                return <path key={p.key} fill={p.color}
                  d={`M${x},${yy + hh} V${yy + r} Q${x},${yy} ${x + r},${yy} H${x + bw - r} Q${x + bw},${yy} ${x + bw},${yy + r} V${yy + hh} Z`} />;
              })}
              {i % every === 0 && <text x={L + i * slot + slot / 2} y={H - 6} textAnchor="middle" className="fill-ink-faint font-body text-[11px]">{dayShort(d.date)}</text>}
            </g>);
        })}
        <line x1={L} x2={w} y1={y(0)} y2={y(0)} stroke="var(--line-2)" strokeWidth="1" />
      </svg>
      {empty && <p className="absolute inset-x-0 top-[40%] m-0 text-center text-[14px] text-ink-faint">No usage in this range yet.</p>}
      {hover !== null && days[hover] && (() => {
        const d = days[hover], left = Math.min(Math.max(L + hover * slot + slot / 2, 90), w - 90) + (box.current ? parseFloat(getComputedStyle(box.current).paddingLeft) || 0 : 0);
        return (
          <div role="tooltip" className="pointer-events-none absolute top-0 z-10 min-w-[180px] -translate-x-1/2 rounded-field border border-edge bg-surface px-3.5 py-3 text-[13px] shadow-pop" style={{ left }}>
            <div className="mb-1.5 font-bold text-ink">{dayShort(d.date)} · {money(d.cost)}</div>
            {MODELS.map((m) => (d[m.key] || 0) > 0 && (
              <div key={m.key} className="flex items-center justify-between gap-4 text-ink-dim">
                <span className="inline-flex items-center gap-1.5"><span className="size-2 rounded-[2px]" style={{ background: m.color }} />{m.name}</span><span className="tabular-nums">{money(d[m.key])}</span>
              </div>))}
            <div className="mt-1.5 border-t border-line pt-1.5 text-ink-faint">{num(d.requests)} requests · {num(d.sessions)} sessions</div>
          </div>);
      })()}
    </div>
  );
}

/** Labelled horizontal bars, longest first: [{ label, n }]. */
export function BarList({ items, empty = "Nothing yet." }) {
  if (!items || !items.length) return <p className="empty">{empty}</p>;
  const max = Math.max(...items.map((x) => x.n));
  return (
    <ul className="m-0 flex list-none flex-col gap-3 px-6 pt-1 pb-6 max-md:px-4">
      {items.map((x) => (
        <li key={x.label} className="grid grid-cols-[minmax(0,9rem)_minmax(0,1fr)_auto] items-center gap-3 text-[14px]">
          <span className="truncate text-ink-dim">{x.label}</span>
          <span className="h-2.5 rounded-full bg-tint"><span className="block h-full rounded-full bg-accent" style={{ width: `${Math.max(2, (100 * x.n) / max)}%` }} /></span>
          <span className="text-right font-bold tabular-nums">{num(x.n)}</span>
        </li>))}
    </ul>
  );
}

/** Each model's share of usage value, as one thin bar with gaps, for a table row. */
export function ModelMix({ day }) {
  const total = MODELS.reduce((n, m) => n + (day[m.key] || 0), 0);
  if (!total) return <span className="text-ink-faint">n/a</span>;
  const label = MODELS.filter((m) => day[m.key]).map((m) => `${m.name} ${Math.round((100 * day[m.key]) / total)}%`).join(", ");
  return (
    <span className="flex h-2.5 w-28 gap-0.5 overflow-hidden rounded-full" role="img" aria-label={label} title={label}>
      {MODELS.map((m) => (day[m.key] || 0) > 0 && <span key={m.key} className="h-full" style={{ width: `${(100 * day[m.key]) / total}%`, background: m.color }} />)}
    </span>
  );
}
