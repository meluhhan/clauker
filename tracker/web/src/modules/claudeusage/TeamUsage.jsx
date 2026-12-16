import { useMemo, useState } from "react";
import { Callout, CardSkeleton, Pill, SectionHead, Stat, StatsSkeleton, scrollRegion } from "../../components/ui.jsx";
import { useGet } from "./useGet.js";
import { Card, Legend, ModelMix } from "./parts.jsx";
import { dayShort, money, num } from "./format.js";

/* Team usage: everyone's last 30 days, busiest first, with a plain suggestion where a seat may not fit. The suggestions
   flag people to talk to; they never change a seat on their own. */
const COLS = [
  ["person", "Person", (m) => m.person],
  ["active_days", "Active days", (m) => m.active_days],
  ["requests", "Requests", (m) => m.last30.requests],
  ["cost", "Usage value", (m) => m.last30.cost],
  ["mix", "Models", null],
  ["commits", "Claude commits", (m) => m.last30.commits],
  ["lines", "Lines added", (m) => m.last30.lines_added],
  ["limits", "Limit hits", (m) => m.last30.rate_limited],
  ["last", "Last active", (m) => m.last_active || ""],
  ["fit", "Suggestion", (m) => m.fit || ""],
];
const SEAT_TONE = { premium: "info", standard: "mute" };

export default function TeamUsage() {
  const { data, error } = useGet("/api/claude-usage/team");
  const [q, setQ] = useState("");
  const [sort, setSort] = useState(["cost", -1]);
  const members = useMemo(() => {
    if (!data) return [];
    const get = COLS.find((c) => c[0] === sort[0])[2];
    const t = q.trim().toLowerCase();
    return data.members.filter((m) => !t || m.person.toLowerCase().includes(t))
      .slice().sort((a, b) => { const x = get(a), y = get(b); return (x < y ? -1 : x > y ? 1 : 0) * sort[1]; });
  }, [data, q, sort]);

  const who = data && data.scope === "team" ? "Your team's" : "Everyone's";
  const head = <SectionHead title="Team usage" sub={`${who} Claude Code use over the last 30 days, valued at API list prices.`} />;
  if (error) return <section className="section">{head}<Callout>{error}</Callout></section>;
  if (!data) return <section className="section">{head}<StatsSkeleton count={4} className="grid grid-cols-4 gap-4 max-lg:grid-cols-2" /><CardSkeleton lines={8} /></section>;

  const all = data.members;
  const active = all.filter((m) => m.last30.requests > 0).length;
  const total = all.reduce((n, m) => n + m.last30.cost, 0);
  const requests = all.reduce((n, m) => n + m.last30.requests, 0);
  const review = all.filter((m) => m.fit).length;
  const by = (key) => setSort(([k, dir]) => [key, k === key ? -dir : key === "person" || key === "last" ? 1 : -1]);

  return (
    <section className="section">
      {head}
      {data.scope === "device" && (
        <Callout>This device records only its owner's usage, so the team shows one person. Everyone appears here once the shared tracker is live.</Callout>
      )}
      <div className="grid grid-cols-4 gap-4 max-lg:grid-cols-2">
        <Stat label="People active" value={`${num(active)} of ${num(all.length)}`} />
        <Stat label="Usage value" value={money(total)} />
        <Stat label="Requests" value={num(requests)} />
        <Stat label="Seats to review" value={num(review)} alert={review > 0} />
      </div>

      <Card title="People" note={`Updated ${data.generated_at}. Select a column name to sort by it.`}
        actions={<div className="flex flex-wrap items-center gap-4"><Legend />
          <label className="sr-only" htmlFor="team-find">Search people</label>
          <input id="team-find" type="search" placeholder="Search people" value={q} onChange={(e) => setQ(e.target.value)}
            className="h-10 w-[clamp(200px,22vw,280px)] rounded-full border-0 bg-paper-2 px-4 text-[14px] shadow-[inset_0_0_0_1px_var(--line-2)] placeholder:text-ink-faint focus-visible:outline-2 focus-visible:outline-accent max-md:w-full" /></div>}>
        <div className="tbl-wrap" {...scrollRegion("People and their usage")}>
          <table>
            <thead><tr>
              {COLS.map(([key, label, get]) => {
                const isNum = key !== "person" && key !== "last" && key !== "fit" && key !== "mix";
                const on = sort[0] === key;
                return (
                  <th key={key} className={isNum ? "num" : ""} aria-sort={on ? (sort[1] > 0 ? "ascending" : "descending") : undefined}>
                    {get ? <button type="button" onClick={() => by(key)} className="cursor-pointer border-0 bg-transparent p-0 font-[inherit] text-[inherit] hover:text-ink">
                      {label}{on ? (sort[1] > 0 ? " ↑" : " ↓") : ""}</button> : label}
                  </th>);
              })}
            </tr></thead>
            <tbody>
              {members.length ? members.map((m) => (
                <tr key={m.person}>
                  <td><div className="flex min-w-0 flex-col gap-1"><b className="font-semibold">{m.person}</b>{m.seat && <span><Pill tone={SEAT_TONE[m.seat] || "mute"}>{m.seat[0].toUpperCase() + m.seat.slice(1)} seat</Pill></span>}</div></td>
                  <td className="num">{num(m.active_days)}</td>
                  <td className="num">{num(m.last30.requests)}</td>
                  <td className="num">{money(m.last30.cost)}</td>
                  <td><ModelMix day={m.last30} /></td>
                  <td className="num">{num(m.last30.commits)}</td>
                  <td className="num">+{num(m.last30.lines_added)}</td>
                  <td className="num">{m.last30.rate_limited ? <span className="font-bold text-warn">{num(m.last30.rate_limited)}</span> : "0"}</td>
                  <td className="whitespace-nowrap">{m.last_active ? dayShort(m.last_active) : "Never"}</td>
                  <td>{m.fit ? <Pill tone="warn">{m.fit}</Pill> : <span className="text-ink-faint">None</span>}</td>
                </tr>)) : <tr><td colSpan={COLS.length} className="empty">{q ? `No one matches "${q}".` : "No usage recorded yet."}</td></tr>}
            </tbody>
          </table>
        </div>
      </Card>
      <p className="m-0 text-center text-[13px] text-ink-faint">Only counts, times and costs are recorded. Prompts, code and replies never are.</p>
    </section>
  );
}
