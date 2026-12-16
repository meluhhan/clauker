# Usage dashboard (web)

The page the tracker writes to `~/Claude Usage/index.html`, built to match **Wohlig One** so it can move into the portal.

```
web/
├── src/modules/claudeusage/   ← the feature: portable, drops into Wohlig One unchanged
│   ├── index.jsx              routes: /app/claude-usage, /app/claude-usage/team
│   ├── MyUsage.jsx            one person: tiles, chart by model, tips, keys, commits, daily table
│   ├── TeamUsage.jsx          everyone: figures, sortable people table, seat suggestions
│   ├── parts.jsx              tiles, range switch, usage chart, bar list, model mix
│   ├── format.js, useGet.js
├── src/components/ui.jsx      ← stand-in for Wohlig One's ui.jsx (same names and props)
├── src/components/Shell.jsx   ← stand-in for Wohlig One's top bar
├── src/api.js                 ← stand-in for Wohlig One's api(): answers from the data in the page
├── src/styles.css             ← the Wohlig theme under Wohlig One's Tailwind names
└── brand.config.json          ← same keys as Wohlig One's
```

Same stack as Wohlig One: React 18, React Router 6, Tailwind CSS 4 (no preflight), Radix UI, Vite 6.

## Build

```bash
cd tracker/web
npm install
npm run dev     # http://localhost:5173 with made-up sample data (src/sample.js)
npm run build   # writes ../internal/dashboard/web/index.html (one file, ~400 KB, fonts included)
```

Commit the built `internal/dashboard/web/index.html`: Go embeds it, so `go build` needs no Node. The tracker puts the data into its
`<script id="claudetrack-data">` slot (`internal/dashboard/write.go`). The page opens from disk with no network: everything is
inlined and the content security policy refuses anything else.

## Wohlig One

Wohlig One has its own Claude usage pages (a branch of hr-automation), built in its own patterns and reading
the numbers the shared tracker copies into Cloud SQL (`internal/cloudsql`, see `deploy/k8s/README.md`).
They reuse this folder's chart (`parts.jsx`) and number formats (`format.js`): change those here first, then
copy them across.

The module uses only `components/ui.jsx` (`SectionHead`, `Stat`, `Pill`, `Callout`, `Icon`, `StatsSkeleton`, `CardSkeleton`,
`scrollRegion`), `api.js` (`api`, `apiMsg`), the classes `card`, `card-h`, `card-b`, `tbl-wrap`, `num`, `empty`, and theme names
that Wohlig One already has.
