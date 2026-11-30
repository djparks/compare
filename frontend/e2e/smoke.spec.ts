import { expect, test } from "@playwright/test";
import { compare, useBackend } from "./backend";

const MOD = process.platform === "darwin" ? "Meta" : "Control";

test.describe("text comparison", () => {
  test.beforeEach(async ({ page }) => {
    await useBackend(page);
    await page.goto("/");
    await compare(page, "/e2e/left.go", "/e2e/right.go");
  });

  test("opens with aligned panes and navigates differences", async ({ page }) => {
    await expect(page.getByRole("tab", { name: /left\.go ↔ right\.go/ })).toBeVisible();
    const status = page.locator("footer.status").last();
    await expect(status).toContainText("difference");
    // Both panes are exactly as tall: fillers keep rows level.
    const heights = await page.locator(".pane .cm-content").evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height));
    expect(heights).toHaveLength(2);
    expect(heights[0]).toBe(heights[1]);
    // From the top of the file, F8 goes to the first difference (it
    // doesn't wrap, so the cursor must start above it).
    await page.locator(".pane .cm-content").first().click();
    await page.keyboard.press(`${MOD}+${process.platform === "darwin" ? "ArrowUp" : "Home"}`);
    await page.keyboard.press("F8");
    await expect(status).toContainText("Difference 1 of");
  });

  test("marks changes without relying on colour", async ({ page }) => {
    await expect(page.locator(".cm-kind-gutter .k-changed").first()).toBeVisible();
    await expect(page.locator(".cm-kind-gutter .k-added").first()).toHaveText("+");
  });

  test("highlights syntax", async ({ page }) => {
    await expect(page.locator(".pane .tok-keyword").first()).toBeVisible();
  });

  test("opens the context menu from the keyboard", async ({ page }) => {
    await page.locator(".pane .cm-content").first().click();
    await page.keyboard.press("Shift+F10");
    const menu = page.getByRole("menu");
    await expect(menu).toBeVisible();
    await expect(menu.getByRole("menuitem", { name: /Find/ })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(menu).toBeHidden();
  });

  test("finds text", async ({ page }) => {
    await page.locator(".pane .cm-content").first().click();
    await page.keyboard.press(`${MOD}+f`);
    await expect(page.locator(".cm-search")).toBeVisible();
  });
});

test("folder comparison: tree, filters and keyboard", async ({ page }) => {
  await useBackend(page);
  await page.goto("/");
  await compare(page, "/e2e/L", "/e2e/R");
  const tree = page.getByRole("tree", { name: "Folder comparison" });
  await expect(tree.getByRole("treeitem")).not.toHaveCount(0);
  await expect(tree).toContainText("only.txt");
  await page.getByRole("radio", { name: "Orphans" }).click();
  // Rows that exist on both sides are hidden ("extra.txt" contains
  // "a.txt", so match the row's file name exactly).
  await expect(tree.getByRole("treeitem", { name: /(^|\s)a\.txt\b/ })).toHaveCount(0);
  await expect(tree.getByRole("treeitem", { name: /(^|\s)b\.txt\b/ })).toHaveCount(0);
  await expect(tree).toContainText("extra.txt");
  await tree.focus();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Shift+F10");
  await expect(page.getByRole("menu")).toBeVisible();
});

test("table comparison pairs rows by key", async ({ page }) => {
  await useBackend(page);
  await page.goto("/");
  await compare(page, "/e2e/left.csv", "/e2e/right.csv");
  await expect(page.getByRole("tab", { name: /left\.csv/ })).toBeVisible();
  await page.getByRole("button", { name: /Keys:/ }).click();
  await page.getByRole("dialog", { name: "Key columns" }).getByLabel("id").check();
  await expect(page.locator("footer.status").last()).toContainText("1 changed");
});

test("keyboard-only: shortcuts, settings and the cheat sheet", async ({ page }) => {
  await useBackend(page);
  await page.goto("/");
  // Tab reaches the path fields and the Compare button.
  await page.locator(".home input[type=text]").first().focus();
  await page.keyboard.press("Tab");
  await expect(page.locator(":focus")).toBeVisible();
  await page.keyboard.press(`${MOD}+/`);
  await expect(page.getByRole("heading", { name: "Keyboard shortcuts" })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.keyboard.press(`${MOD}+,`);
  await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();
});

test("colour-blind palette", async ({ page }) => {
  await useBackend(page, { palette: "colorblind" });
  await page.goto("/");
  await expect(page.locator("html")).toHaveAttribute("data-palette", "colorblind");
});
