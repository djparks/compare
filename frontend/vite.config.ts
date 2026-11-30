import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [svelte()],
  build: {
    outDir: "dist",
    emptyOutDir: true, // public/.gitkeep is copied back in, keeping dist in git
  },
  test: {
    include: ["test/**/*.test.ts"], // e2e/ runs under Playwright
  },
});
