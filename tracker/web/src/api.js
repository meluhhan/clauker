/* The same contract as Wohlig One's api(): returns { ok, status, data }. The module only ever calls these two reads:

     GET /api/claude-usage/summary   one person's usage (the Summary from internal/dashboard/summarize.go)
     GET /api/claude-usage/team      { generated_at, members: [Member] } (internal/dashboard/team.go)

   Here, as a page opened from disk, both answer from the data the tracker wrote into the page. Inside Wohlig One, the
   portal's own api() calls its server, which asks the shared tracker. */
async function embedded() {
  const el = document.getElementById("claudetrack-data");
  let data = null;
  try { data = el ? JSON.parse(el.textContent) : null; } catch { data = null; }
  if (data || !import.meta.env.DEV) return data;
  return (await import("./sample.js")).SAMPLE;   // development only: left out of the built page
}

export async function api(method, url) {
  const data = await embedded();
  if (method !== "GET") return { ok: false, status: 405, data: { error: "This page only shows data." } };
  if (!data) return { ok: false, status: 503, data: { error: "No usage has been recorded yet. Please use Claude Code for a few minutes, then reload this page." } };
  if (url === "/api/claude-usage/summary") return { ok: true, status: 200, data };
  if (url === "/api/claude-usage/team") return { ok: true, status: 200, data: { generated_at: data.generated_at, members: data.team || [], scope: "device" } };
  return { ok: false, status: 404, data: { error: "Not found." } };
}
export const apiMsg = (r) => (r.data && r.data.error) || "Something went wrong. Please try again.";
