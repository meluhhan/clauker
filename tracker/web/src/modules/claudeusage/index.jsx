import { lazy } from "react";
/* Claude usage: each person's own Claude Code usage, and the team's. Loads only when opened.
   Portable: it imports only what Wohlig One also has (components/ui.jsx, api.js, the theme's Tailwind names),
   so this folder can be copied into Wohlig One's src/modules/ unchanged. See README.md. */
const MyUsage = lazy(() => import("./MyUsage.jsx"));
const TeamUsage = lazy(() => import("./TeamUsage.jsx"));

export const routes = [
  { path: "/app/claude-usage", element: <MyUsage /> },
  { path: "/app/claude-usage/team", element: <TeamUsage /> },
];
