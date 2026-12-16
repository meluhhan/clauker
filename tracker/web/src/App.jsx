import { Suspense } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import Shell from "./components/Shell.jsx";
import { PageSkeleton } from "./components/ui.jsx";

/* Features live in src/modules/<name>/index.jsx and export `routes = [{ path, element }]`, exactly as in Wohlig One,
   so a module moves between the two without changes. */
const modules = import.meta.glob("./modules/*/index.jsx", { eager: true });
const moduleRoutes = Object.values(modules).flatMap((m) => m.routes || []);

export default function App() {
  return (
    <Routes>
      <Route element={<Shell />}>
        {moduleRoutes.map((r) => <Route key={r.path} path={r.path} element={<Suspense fallback={<PageSkeleton />}>{r.element}</Suspense>} />)}
        <Route path="*" element={<Navigate to="/app/claude-usage" replace />} />
      </Route>
    </Routes>
  );
}
