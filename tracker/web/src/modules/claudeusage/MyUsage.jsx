import { useMemo, useState } from "react";
import { Callout, CardSkeleton, Icon, Pill, SectionHead, StatsSkeleton, scrollRegion } from "../../components/ui.jsx";
import { useGet } from "./useGet.js";
import { BarList, Card, Legend, RangeSwitch, Tile, Tiles, UsageChart } from "./parts.jsx";
import { dayShort, hours, money, num, pct, sum } from "./format.js";

/* My usage: one person's Claude Code usage over 7, 30 or 90 days. What is measured, never what was said: counts, time
   and the value of the usage at API list prices. Prompts, code and replies are never recorded. */
const cap = (s) => s.charAt(0).toUpperCase() + s.slice(1);

/* The person's Claude seat and plan as Claude Code reports them ("Standard seat · Team plan"), and a note when the seat
   may not fit their use. Nothing shows when the data has no seat. */
function SeatPills({ seat, plan, fit }) {
  if (!seat) return null;
  return (
    <>
      <Pill tone={seat === "premium" ? "info" : "mute"}>{cap(seat)} seat{plan ? ` · ${cap(plan)} plan` : ""}</Pill>
      {fit && <Pill tone="warn">{fit}</Pill>}
    </>
  );
}

export default function MyUsage() {
  const { data, error } = useGet("/api/claude-usage/summary");
  const [range, setRange] = useState(30);
  const days = useMemo(() => (data ? data.days.slice(-range) : []), [data, range]);
  const t = useMemo(() => sum(days), [days]);

  const head = (
    <SectionHead title="My Claude usage"
      sub={data ? `Your Claude Code use over the last ${range} days, valued at API list prices. Updated ${data.generated_at}.` : "Your Claude Code use, valued at API list prices."}
      actions={<><SeatPills seat={data?.seat} plan={data?.plan} fit={data?.fit} /><RangeSwitch value={range} onChange={setRange} /></>} />
  );
  if (error) return <section className="section">{head}<Callout>{error}</Callout></section>;
  if (!data) return <section className="section">{head}<StatsSkeleton count={8} className="grid grid-cols-4 gap-4 max-lg:grid-cols-2" /><CardSkeleton lines={6} /></section>;

  const W = data.work;
  const decided = (t.edits_accepted || 0) + (t.edits_rejected || 0);
  const shown = days.filter((d) => d.requests || d.sessions || d.commits || d.keys_blocked || d.my_commits || d.my_prs_opened).slice().reverse();

  return (
    <section className="section">
      {head}
      <Tiles>
        <Tile label="Usage value" value={money(t.cost)} note="at API list prices; covered by your seat" />
        <Tile label="Requests" value={num(t.requests)} note={`${num(t.sessions)} sessions`} />
        <Tile label="Claude working" value={hours(t.claude_minutes)} note={t.you_minutes ? `${hours(t.you_minutes)} of your active time` : "time Claude spent on your tasks"} />
        <Tile label="Edits accepted" value={pct(t.edits_accepted, decided)} note={decided ? `${num(decided)} edits suggested` : "no edit decisions yet"} />
        <Tile label="Your commits" value={W ? num(t.my_commits) : "n/a"} note={W ? `${num(t.my_claude_commits)} with Claude as co-author` : "not counted on this device"} />
        <Tile label="Your pull requests" value={W && W.prs_known ? `${num(t.my_prs_opened)} · ${num(t.my_prs_merged)}` : "n/a"} note={W && W.prs_known ? "opened · merged" : "see the note on commits below"} />
        <Tile label="Lines changed by Claude" value={`+${num(t.lines_added)}`} note={`−${num(t.lines_removed)} removed · ${num(t.commits)} commits, ${num(t.prs)} PRs by Claude`} />
        <Tile label="Keys blocked" value={num(t.keys_blocked)} tone={t.keys_blocked ? "bad" : undefined} note="prompts stopped before they were sent" />
      </Tiles>

      <Card title="Usage value by day" note="Each bar is one day, split by model. Point at a bar for the details." actions={<Legend />}>
        <UsageChart days={days} />
      </Card>

      <div className="grid grid-cols-2 gap-6 max-lg:grid-cols-1">
        <Card title="Suggestions" note="From the last 30 days.">
          {data.tips && data.tips.length ? (
            <ul className="m-0 flex list-none flex-col gap-3 px-6 pt-1 pb-6 max-md:px-4">
              {data.tips.map((tip) => (
                <li key={tip} className="flex gap-3 text-[14.5px] text-ink-dim"><span className="mt-0.5 grid size-7 flex-none place-items-center rounded-[10px] bg-tint text-accent [&>svg]:size-4"><Icon name="check" /></span><span>{tip}</span></li>))}
            </ul>
          ) : <p className="empty">Nothing to suggest right now. Your usage looks well balanced.</p>}
        </Card>
        <Card title="Where you work" note="Sessions by app, last 30 days.">
          <BarList items={data.surfaces} empty="No sessions in the last 30 days." />
        </Card>
      </div>

      <div className="grid grid-cols-2 gap-6 max-lg:grid-cols-1">
        <Card title="Keys blocked" note="Prompts that held an access key, by kind. Last 30 days.">
          {data.key_kinds && data.key_kinds.length
            ? <section className="section"><BarList items={data.key_kinds} /><p className="mx-6 mb-5 -mt-2 text-[13px] text-ink-faint">If a blocked key was real, please replace it with a new one.</p></section>
            : <p className="empty">None in the last 30 days.</p>}
        </Card>
        <Card title="About your commits and pull requests">
          <p className="card-b m-0 text-[14.5px] text-ink-dim">{workNote(W)}</p>
        </Card>
      </div>

      <Card title="Day by day" note="Every day with activity in the range, newest first.">
        <div className="tbl-wrap" {...scrollRegion("Usage by day")}>
          <table>
            <thead><tr>
              <th>Day</th><th className="num">Usage value</th><th className="num">Requests</th><th className="num">Sessions</th>
              <th className="num">Your commits</th><th className="num">Your PRs</th><th className="num">Claude commits</th><th className="num">Lines + / −</th><th className="num">Keys blocked</th>
            </tr></thead>
            <tbody>
              {shown.length ? shown.map((d) => (
                <tr key={d.date}>
                  <td className="whitespace-nowrap">{dayShort(d.date)}</td><td className="num">{money(d.cost)}</td><td className="num">{num(d.requests)}</td><td className="num">{num(d.sessions)}</td>
                  <td className="num">{num(d.my_commits)}</td><td className="num">{num(d.my_prs_opened)}</td><td className="num">{num(d.commits)}</td>
                  <td className="num">+{num(d.lines_added)} / −{num(d.lines_removed)}</td><td className="num">{num(d.keys_blocked)}</td>
                </tr>)) : <tr><td colSpan={9} className="empty">No usage in this range.</td></tr>}
            </tbody>
          </table>
        </div>
      </Card>

      <p className="m-0 text-center text-[13px] text-ink-faint">Only counts, times and costs are recorded. Your prompts, code and Claude's replies never are.</p>
    </section>
  );
}

function workNote(W) {
  if (!W) return "Your own commits and pull requests are not counted here.";
  const parts = [`Counted from ${W.repos} git folder(s) on this device: your commits by your work email, on every branch, without merges. Pull requests come from your own GitHub sign-in. Only dates and counts are read; no messages, code or project names. Updated every hour.`];
  if (W.git_note) parts.push(`Commits: ${W.git_note}.`);
  if (W.bulk_commits) parts.push(`${W.bulk_commits} very large commit(s), over 5,000 lines (imports, data or generated files), count as commits but not toward line totals.`);
  if (W.pr_note) parts.push(`Pull requests: ${W.pr_note}.`);
  return parts.join(" ");
}
