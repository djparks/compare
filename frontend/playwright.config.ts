// UI smoke tests: the built frontend (vite preview) in the installed Chrome,
// with a stand-in for the Go backend that replays answers recorded from the
// real one (e2e/fixtures.json, made by `go test ./internal/ui -run
// E2EFixtures -update`). Run: make e2e (or npm run build && npm run e2e).
import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "e2e",
  timeout: 20_000,
  fullyParallel: true,
  reporter: [["list"]],
  use: {
    baseURL: "http://localhost:4174",
    channel: "chrome", // the installed Chrome: no browser download
    viewport: { width: 1400, height: 860 },
  },
  webServer: {
    command: "npx vite preview --port 4174 --strictPort",
    url: "http://localhost:4174",
    reuseExistingServer: !process.env.CI,
  },
});
