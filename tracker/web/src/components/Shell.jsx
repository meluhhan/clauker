import { useState } from "react";
import { NavLink, Outlet } from "react-router-dom";
import { Tooltip } from "radix-ui";
import { BRAND, PRODUCT } from "../brand.js";
import { currentTheme, setTheme } from "../theme.js";
import { ICON_BTN, Icon, Tip } from "./ui.jsx";

/* The frame, as in Wohlig One: one floating, rounded top bar (name, the pages, the theme switch) over plain ivory, and the
   page below it. Inside Wohlig One the portal's own Shell is used and these pages sit under its menu instead. */
const PAGES = [["/app/claude-usage", "My usage", "user"], ["/app/claude-usage/team", "Team", "people"]];
const LINK = "inline-flex h-10 items-center gap-2 rounded-full px-3.5 font-body text-[15px] leading-none whitespace-nowrap no-underline transition-colors duration-150 max-xs:px-2.5 [&>svg]:size-[18px] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent";

export default function Shell() {
  const [theme, setThemeState] = useState(currentTheme);
  const flip = () => { const t = theme === "dark" ? "light" : "dark"; setTheme(t); setThemeState(t); };
  return (
    <Tooltip.Provider delayDuration={350}>
      <div className="flex min-h-dvh flex-col">
        <a className="fixed -top-[60px] left-3 z-80 rounded-field bg-surface px-4 py-2.5 text-ink focus:top-3" href="#main">Skip to content</a>
        <header className="sticky top-0 z-30 px-8 pt-3.5 pb-1 max-md:px-3 max-md:pt-2.5 print:hidden">
          <div className="mx-auto flex h-[66px] max-w-[1296px] items-center gap-2 rounded-full border border-white/95 bg-paper/75 pr-2.5 pl-6 shadow-navcap backdrop-blur-[12px] backdrop-saturate-[1.4] dark:border-ivory/10 dark:bg-surface/80 max-md:h-14 max-md:pl-4">
            <span className="inline-flex flex-none items-center gap-2.5">
              <span className="font-display text-[22px] leading-none font-semibold tracking-[-0.02em] text-maroon dark:text-ivory max-md:text-[19px]">{BRAND.product.company}</span>
              <span className="border-l border-line-2 pl-2.5 font-display text-[18px] leading-none text-ink-dim max-sm:hidden">{PRODUCT}</span>
            </span>
            <nav className="ml-auto flex items-center gap-0.5" aria-label="Pages">
              {PAGES.map(([to, label, icon]) => (
                <NavLink key={to} to={to} end className={({ isActive }) => `${LINK} ${isActive ? "bg-tint font-bold text-accent" : "text-ink-dim hover:bg-tint hover:text-ink"}`}>
                  <Icon name={icon} /><span>{label}</span>
                </NavLink>))}
            </nav>
            <Tip text={theme === "dark" ? "Light theme" : "Dark theme"}>
              <button type="button" className={`inline-grid ${ICON_BTN} ml-1`} onClick={flip} aria-label={theme === "dark" ? "Switch to the light theme" : "Switch to the dark theme"}><Icon name="contrast" /></button>
            </Tip>
          </div>
        </header>
        <main id="main" tabIndex={-1} className="mx-auto flex w-full max-w-[1360px] flex-1 flex-col gap-6 px-8 pt-8 pb-12 focus:outline-0 max-md:gap-5 max-md:px-4 max-md:pt-6">
          <Outlet />
        </main>
      </div>
    </Tooltip.Provider>
  );
}
