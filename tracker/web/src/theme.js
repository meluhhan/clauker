/* Light and dark, under the same storage key as Wohlig One, so a choice made in one carries to the other on the same site. */
export const THEME_KEY = "hr_theme";
const systemDark = () => !!(window.matchMedia && matchMedia("(prefers-color-scheme: dark)").matches);
function saved() {
  try { const t = localStorage.getItem(THEME_KEY); return t === "dark" || t === "light" ? t : null; } catch { return null; }
}
export const currentTheme = () => saved() || (systemDark() ? "dark" : "light");
export function setTheme(t) {
  try { localStorage.setItem(THEME_KEY, t); } catch { /* storage blocked: the choice lasts until the page closes */ }
  document.documentElement.setAttribute("data-theme", t);
}
