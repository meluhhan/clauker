/* Made-up data for `npm run dev`, so the page can be worked on without a tracker. Never real people. Seeded, so it is the
   same on every reload. Not used in the built page unless the tracker wrote no data and the build is a dev build. */
let seed = 7;
const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
const day = (i) => { const d = new Date(Date.UTC(2026, 11, 15) - i * 864e5); return d.toISOString().slice(0, 10); };

function makeDay(date, scale) {
  const on = rnd() > 0.25 ? 1 : 0, r = Math.round(on * scale * (20 + rnd() * 140));
  const opus = +(r * 0.06 * rnd()).toFixed(2), sonnet = +(r * 0.02 * rnd()).toFixed(2), haiku = +(r * 0.002).toFixed(2);
  return {
    date, sessions: on * Math.round(1 + rnd() * 6), requests: r, cost: +(opus + sonnet + haiku).toFixed(2), opus, sonnet, haiku, other: 0,
    input_tokens: r * 900, output_tokens: r * 400, cache_read_tokens: r * 9000, cache_write_tokens: r * 700,
    commits: on * Math.round(rnd() * 3), prs: on && rnd() > 0.8 ? 1 : 0, lines_added: Math.round(r * 4 * rnd()), lines_removed: Math.round(r * rnd()),
    edits_accepted: Math.round(r / 8), edits_rejected: Math.round(r / 60), you_minutes: 0, claude_minutes: +(r * 0.4).toFixed(1),
    errors: on && rnd() > 0.9 ? 1 : 0, rate_limited: 0, tool_denials: on && rnd() > 0.85 ? 1 : 0, keys_blocked: on && rnd() > 0.95 ? 1 : 0,
    my_commits: on * Math.round(rnd() * 5), my_claude_commits: on * Math.round(rnd() * 2), my_lines_added: Math.round(rnd() * 400), my_lines_removed: Math.round(rnd() * 90),
    my_prs_opened: on && rnd() > 0.85 ? 1 : 0, my_prs_merged: on && rnd() > 0.9 ? 1 : 0,
  };
}
const sum = (days) => days.reduce((t, d) => { for (const k in d) if (typeof d[k] === "number") t[k] = +((t[k] || 0) + d[k]).toFixed(2); return t; }, {});
const days = Array.from({ length: 90 }, (_, i) => makeDay(day(89 - i), 1));
const people = [["dev.one@example.com", "premium", 2.2], ["dev.two@example.com", "premium", 1.4], ["dev.three@example.com", "standard", 1], ["dev.four@example.com", "standard", 0.4], ["dev.five@example.com", "premium", 0.05]];
const team = people.map(([person, seat, scale]) => {
  const d = Array.from({ length: 30 }, (_, i) => makeDay(day(29 - i), scale));
  const last30 = sum(d), active = d.filter((x) => x.requests > 0);
  if (person === "dev.three@example.com") last30.rate_limited = 5;
  return { person, seat, last_active: active.length ? active[active.length - 1].date : "", active_days: active.length, last30,
    fit: last30.rate_limited >= 3 ? "Hits the usage limit often: consider Premium" : seat === "premium" && active.length < 4 ? "Light use for a Premium seat" : "" };
}).sort((a, b) => b.last30.cost - a.last30.cost);

export const SAMPLE = {
  person: "dev.one@example.com", seat: "standard", plan: "team", generated_at: "2026-12-15 18:30 IST", days,
  last7: sum(days.slice(-7)), last30: sum(days.slice(-30)),
  surfaces: [{ label: "IDE / scripts", n: 41 }, { label: "Terminal", n: 12 }, { label: "Desktop app", n: 3 }],
  key_kinds: [{ label: "AWS access key", n: 1 }],
  tips: ["4 short session(s) used Opus ($0.84). Quick questions and small edits run fine on Sonnet or Haiku: try /model."],
  skipped_lines: 0,
  work: { repos: 3, bulk_commits: 1, prs_known: true },
  team,
};
