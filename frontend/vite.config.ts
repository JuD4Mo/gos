import { defineConfig } from "vite";

// Wails serves the built files from an embedded filesystem; relative asset
// URLs keep everything working offline under its custom scheme.
export default defineConfig({
  base: "./",
  build: {
    target: "es2022",
    outDir: "dist",
    emptyOutDir: true,
    chunkSizeWarningLimit: 6000,
    assetsInlineLimit: 0,
  },
  worker: { format: "es" },
});
