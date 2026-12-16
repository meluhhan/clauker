/* Small building blocks, under the same names and props as Wohlig One's components/ui.jsx, so a module written against
   them runs in both places. Only the parts this app uses are here. Styled with Tailwind classes from the Wohlig theme. */
import { Tabs, Tooltip } from "radix-ui";

/** A 44px icon button (top bar). Add its display yourself (`inline-grid`). */
export const ICON_BTN = "size-11 flex-none cursor-pointer place-items-center rounded-field border-0 bg-transparent p-0 text-ink-dim transition-colors duration-150 hover:bg-tint hover:text-ink [&>svg]:size-5";

/** Props for a box that scrolls (a wide table on a phone): keyboard users can reach it, screen readers name it. */
export const scrollRegion = (label) => ({ tabIndex: 0, role: "region", "aria-label": label });

/** A short name shown on hover or keyboard focus. Give the button its own aria-label too. */
export function Tip({ text, side = "bottom", children }) {
  return (
    <Tooltip.Provider delayDuration={350}>
      <Tooltip.Root>
        <Tooltip.Trigger asChild>{children}</Tooltip.Trigger>
        <Tooltip.Portal><Tooltip.Content side={side} sideOffset={6} className="z-80 rounded-md bg-ink px-2.5 py-1.5 font-body text-[12.5px] leading-[1.2] font-bold text-paper shadow-tip">{text}</Tooltip.Content></Tooltip.Portal>
      </Tooltip.Root>
    </Tooltip.Provider>
  );
}

/** The head of every page: its name, one line on what it is for, and its actions on the right. */
export function SectionHead({ title, accent, sub, actions, tabs, as: Title = "h1", className = "" }) {
  const head = (
    <div className={`flex flex-wrap items-end justify-between gap-x-6 gap-y-4 ${tabs ? "" : className}`}>
      <div className="min-w-0 flex-[1_1_360px]">
        <Title className="m-0 font-display text-[clamp(26px,2.4vw,32px)] leading-[1.15] font-normal tracking-[-0.015em] text-heading">{title}{accent ? ` ${accent}` : ""}</Title>
        {sub && <p className="mt-1.5 mb-0 max-w-[75ch] text-[15px] text-ink-dim">{sub}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center justify-end gap-3 max-md:w-full max-md:justify-start">{actions}</div>}
    </div>
  );
  return tabs ? <div className={`flex flex-col gap-4 ${className}`}>{head}{tabs}</div> : head;
}

/** A figure tile: the number large, its name small above it. */
export const Stat = ({ value, label, alert }) => (
  <div className="card flex flex-col-reverse items-start justify-end gap-1.5 px-5 py-[18px] text-left">
    <span className={`font-display text-[30px] leading-[1.1] font-medium tracking-[-0.01em] tabular-nums max-xs:text-[26px] ${alert ? "text-bad" : ""}`}>{value}</span>
    <span className="font-body text-[13px] leading-[1.3] font-bold text-ink-dim">{label}</span>
  </div>
);

/** A soft note with an info mark. */
export const Callout = ({ children }) => (
  <div className="flex items-start gap-3 rounded-field bg-callout px-4 py-3.5 text-[14.5px] text-ink-dim [&>svg]:mt-0.5 [&>svg]:size-5 [&>svg]:flex-none [&>svg]:text-accent">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M12 11v5M12 8h.01" /></svg>
    <div>{children}</div>
  </div>
);

/* A status pill: a dot and a word on a soft tint. Tones: ok, warn, bad, info, mute. */
const PILL = "inline-flex items-center gap-1.5 rounded-full px-2.5 py-[3px] font-body text-[12px] leading-normal font-semibold whitespace-nowrap before:size-1.5 before:rounded-full before:bg-current before:content-['']";
const PILL_TONE = { ok: "bg-ok-soft text-ok", warn: "bg-warn-soft text-warn", bad: "bg-bad-soft text-bad", info: "bg-tint text-accent", mute: "bg-paper-2 text-ink-faint" };
export const pill = (tone = "") => `${PILL} ${PILL_TONE[tone] || ""}`;
export const Pill = ({ tone = "mute", children }) => <span className={pill(tone)}>{children}</span>;

/* Underlined tabs that switch what a page shows, on Radix Tabs: arrow keys move between them. `views` is [[key, label], ...]. */
const TAB_LIST = "m-0 flex max-w-full flex-nowrap gap-1 overflow-x-auto border-b border-line p-0 [scrollbar-width:none]";
const TAB = "relative inline-flex min-h-11 flex-none cursor-pointer items-center rounded-t-md border-0 bg-transparent px-3.5 py-0 font-body text-[15px] leading-none font-bold whitespace-nowrap text-ink-dim hover:bg-tint-2 hover:text-ink data-[state=active]:text-ink";
const TAB_ON = "text-ink after:absolute after:inset-x-2.5 after:-bottom-px after:h-[3px] after:rounded-t-[3px] after:bg-accent after:content-['']";
export function ViewTabs({ views, view, onView, label }) {
  return (
    <Tabs.Root value={view} onValueChange={onView} activationMode="manual" style={{ minWidth: 0 }}>
      <Tabs.List className={TAB_LIST} aria-label={label}>
        {views.filter(Boolean).map(([k, text]) => <Tabs.Trigger key={k} value={k} aria-controls={undefined} className={`${TAB} ${view === k ? TAB_ON : ""}`}>{text}</Tabs.Trigger>)}
      </Tabs.List>
    </Tabs.Root>
  );
}

/* Icons, under the names Wohlig One's Icon uses for the same ideas. */
const ICON_PATHS = {
  chart: <><path d="M4 20h16" /><path d="M7 16v-5M12 16V7M17 16v-8" /></>,
  pie: <><path d="M11 4.5a8 8 0 1 0 8.5 8.5H11z" /><path d="M14 3.2a8 8 0 0 1 6.8 6.8H14z" /></>,
  people: <><circle cx="9" cy="8" r="3.5" /><path d="M2.5 20c.7-3.5 3.3-5.5 6.5-5.5s5.8 2 6.5 5.5" /><path d="M16 4.6a3.5 3.5 0 0 1 0 6.8M18.5 14.8c1.6.8 2.7 2.6 3 5.2" /></>,
  user: <><circle cx="12" cy="8" r="4" /><path d="M4 21c.9-4 4-6.2 8-6.2s7.1 2.2 8 6.2" /></>,
  key: <><circle cx="8" cy="15" r="4" /><path d="m11 12 8.5-8.5M16 7l2.5 2.5M14 9l2 2" /></>,
  shield: <><path d="M12 3 4.5 6v5.5c0 4.5 3.2 8 7.5 9.5 4.3-1.5 7.5-5 7.5-9.5V6z" /><path d="m9 12 2 2 4-4" /></>,
  clock: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>,
  alert: <><path d="M12 3 2 20h20z" /><path d="M12 10v4M12 17h.01" /></>,
  check: <path d="m5 12.5 4.5 4.5L19 7.5" />,
  menu: <path d="M4 7h16M4 12h16M4 17h16" />,
  close: <path d="M6 6l12 12M18 6 6 18" />,
  contrast: <><circle cx="12" cy="12" r="8.5" /><path d="M12 3.5v17a8.5 8.5 0 0 0 0-17z" fill="currentColor" /></>,
};
export const Icon = ({ name, className }) => (
  <svg className={className} aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">{ICON_PATHS[name]}</svg>
);

const MON = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
/** "2026-12-15" as "15 Dec 2026". */
export const shortDate = (s) => {
  if (!s) return "";
  const [y, m, d] = String(s).slice(0, 10).split("-").map(Number);
  return `${d} ${MON[m - 1]} ${y}`;
};

/* Skeletons: the shape of what is coming, softly lit. Never a "Loading…" text. */
const SK = "block animate-skel bg-[linear-gradient(90deg,var(--color-tint)_25%,var(--color-line)_50%,var(--color-tint)_75%)] bg-[length:200%_100%]";
const Busy = ({ children, className = "" }) => <div role="status" aria-busy="true" className={`relative ${className}`}><span className="sr-only">Loading</span>{children}</div>;
export const Skeleton = ({ className = "h-4 w-full" }) => <span aria-hidden="true" className={`${SK} ${/\brounded/.test(className) ? "" : "rounded-md"} ${className}`} />;
export function StatsSkeleton({ count = 4, className = "" }) {
  return <Busy className={className}>{Array.from({ length: count }, (_, i) => (
    <div key={i} className="card flex flex-col items-start gap-1.5 px-5 py-[18px]"><Skeleton className="h-[17px] w-24" /><Skeleton className="h-[33px] w-14" /></div>))}</Busy>;
}
export function CardSkeleton({ lines = 3 }) {
  return (
    <Busy className="card overflow-hidden p-0">
      <div className="flex items-center justify-between gap-4 border-b border-line px-5 py-4"><Skeleton className="h-5 w-40" /><Skeleton className="h-8 w-24 rounded-full" /></div>
      <div className="flex flex-col gap-3 px-5 py-5">{Array.from({ length: lines }, (_, i) => <Skeleton key={i} className={`h-3.5 ${["w-full", "w-11/12", "w-3/4", "w-5/6"][i % 4]}`} />)}</div>
    </Busy>
  );
}
export function PageSkeleton({ stats = 4 }) {
  return (
    <Busy className="flex flex-col gap-6">
      <div className="flex flex-col gap-3"><Skeleton className="h-8 w-56" /><Skeleton className="h-4 w-96 max-w-full" /></div>
      {stats > 0 && <div className="grid grid-cols-4 gap-4 max-lg:grid-cols-2">{Array.from({ length: stats }, (_, i) => (
        <div key={i} className="card flex flex-col gap-3 px-5 py-4"><Skeleton className="h-3.5 w-24" /><Skeleton className="h-7 w-14" /><Skeleton className="h-3 w-28" /></div>))}</div>}
      <CardSkeleton lines={6} />
    </Busy>
  );
}
