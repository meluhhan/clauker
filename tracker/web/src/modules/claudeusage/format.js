/* Number formats and sums shared by the pages. Pure functions: no React. */
export const money = (v) => "$" + (Math.abs(v || 0) >= 100 ? Math.round(v || 0).toLocaleString("en-IN") : (v || 0).toFixed(2));
export const num = (v) => Math.round(v || 0).toLocaleString("en-IN");
export const hours = (m) => `${((m || 0) / 60).toFixed(1)} h`;
export const pct = (part, whole) => (whole ? `${Math.round((100 * part) / whole)}%` : "n/a");

/** Adds up every number field of the days given. */
export function sum(days) {
  const t = {};
  for (const d of days) for (const k in d) if (typeof d[k] === "number") t[k] = (t[k] || 0) + d[k];
  return t;
}

/** The models, in a fixed order with fixed colours (validated for colour-blind separation): never re-coloured by rank. */
export const MODELS = [
  { key: "opus", name: "Opus", color: "var(--series-opus)" },
  { key: "sonnet", name: "Sonnet", color: "var(--series-sonnet)" },
  { key: "haiku", name: "Haiku", color: "var(--series-haiku)" },
  { key: "other", name: "Other", color: "var(--series-other)" },
];

/** "2026-12-15" as "15 Dec". */
export const dayShort = (iso) => new Date(`${iso}T00:00:00`).toLocaleDateString("en-GB", { day: "numeric", month: "short" });
