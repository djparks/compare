// A stand-in for the Go backend (window.go.ui.App) and the Wails runtime,
// answering with fixtures recorded from the real backend.
import type { Page } from "@playwright/test";
import fixtures from "./fixtures.json" with { type: "json" };

export async function useBackend(page: Page, settings: Record<string, unknown> = {}) {
  await page.addInitScript(
    ({ fx, overrides }) => {
      const f = fx as Record<string, unknown>;
      const calls: { method: string; args: unknown[] }[] = [];
      (window as unknown as { __calls: typeof calls }).__calls = calls;
      const answers: Record<string, (...args: never[]) => unknown> = {
        Settings: () => ({ ...(f.Settings as object), ...overrides }),
        SaveSettings: (s: never) => s,
        Initial: () => ({ tabs: [], homeLeft: "", warning: "", version: "e2e" }),
        Recent: () => [],
        Sessions: () => [],
        DefaultFileTypes: () => f.DefaultFileTypes,
        Classify: (l: string, r: string) => {
          const k = (f.Classify as Record<string, string>)[`${l}|${r}`];
          if (!k) throw new Error(`no fixture for ${l} | ${r}`);
          return k;
        },
        CompareText: () => f.CompareText,
        Rediff: () => f.CompareText,
        OpenFolder: () => f.OpenFolder,
        ScanFolder: () => f.ScanFolder,
        CompareTable: (req: { options: { keys: number[] } | null }) =>
          req.options?.keys?.length ? f["CompareTable:keyed"] : f.CompareTable,
        LineDiff: () => ({ left: [], right: [] }),
        FolderPlan: () => ({ actions: [], skipped: [] }),
      };
      const app = new Proxy(
        {},
        {
          get: (_t, method: string) =>
            async (...args: unknown[]) => {
              calls.push({ method, args });
              const a = answers[method];
              return a ? structuredClone(a(...(args as never[]))) : null;
            },
        },
      );
      (window as unknown as { go: unknown }).go = { ui: { App: app } };
      (window as unknown as { runtime: unknown }).runtime = {
        OnFileDrop: () => {},
        OnFileDropOff: () => {},
        EventsOnMultiple: () => () => {},
        ClipboardGetText: async () => "",
        ClipboardSetText: async () => true,
      };
    },
    { fx: fixtures, overrides: settings },
  );
}

/** Opens a comparison from Home by typing both paths. */
export async function compare(page: Page, left: string, right: string) {
  const inputs = page.locator(".home input[type=text]");
  await inputs.nth(0).fill(left);
  await inputs.nth(1).fill(right);
  await page.getByRole("button", { name: "Compare", exact: true }).click();
}
