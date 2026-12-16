import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { viteSingleFile } from "vite-plugin-singlefile";

// One self-contained index.html (scripts, styles and fonts inlined), so the page opens from disk with no server and no
// network. It is written straight into the Go package, which embeds it and fills in the data (internal/dashboard/write.go).
// `npm run dev` serves it with sample data from src/sample.js.
export default defineConfig({
  plugins: [react(), tailwindcss(), viteSingleFile()],
  build: { outDir: "../internal/dashboard/web", emptyOutDir: true, reportCompressedSize: false },
});
