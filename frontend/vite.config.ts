import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// The Go binary embeds cmd/repohub-gui/dist; the wails runtime is served
// by the Go side at /wails/runtime.js (see docs/wails3-notes.md).
export default defineConfig({
  plugins: [react(), tailwindcss()],
  base: "./",
  build: {
    outDir: "../cmd/repohub-gui/dist",
    emptyOutDir: true,
    rollupOptions: {
      // /wails/runtime.js is served by the Go binary at runtime, not by
      // Vite — keep the dynamic import out of the bundle.
      external: ["/wails/runtime.js"],
    },
  },
  server: {
    port: 5173,
    proxy: {
      // `wails3 dev` serves the app + runtime; point the Vite dev server
      // at it (default port) so /wails/runtime.js resolves in dev too.
      "/wails": { target: "http://localhost:34115", changeOrigin: true },
    },
  },
});
