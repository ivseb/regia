// Wiki personale: condivisione con persone o gruppi scelti (in sola lettura, separazione nel
// database) ed esportazione in Markdown, di una pagina e di tutta la wiki. Nel tenant demo: Anna
// Moretti (dev) condivide con Elena Conti (arch) e con il gruppo Sicurezza (Giulia Sala); Marco
// Ricci (dev2), l'amministratore e il richiedente del portale non la leggono. Le pagine create si
// tolgono alla fine (la wiki ha un limite di pagine).
import { test, expect, type APIRequestContext, type Locator, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

async function seriousA11y(page: Page): Promise<unknown[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; help: string; nodes: { target: string[] }[] }) => ({
        id: v.id,
        help: v.help,
        targets: v.nodes.slice(0, 5).map((n) => n.target),
      }));
  });
}

async function touchTargets(page: Page, scope: string) {
  const boxes = await page
    .getByTestId(scope)
    .locator("button:visible, a:visible")
    .evaluateAll((els) =>
      els.map((e) => ({ name: (e.textContent ?? "").trim().slice(0, 40), h: e.getBoundingClientRect().height })),
    );
  for (const b of boxes) expect(b.h, `altezza di «${b.name}»`).toBeGreaterThanOrEqual(43.5);
}

/** Apre il selettore (scelta multipla), cerca e sceglie la voce, poi lo chiude. */
async function aggiungi(trigger: Locator, cerca: string, voce: string) {
  const page = trigger.page();
  await trigger.click();
  await page.getByRole("combobox", { name: /^Cerca/ }).fill(cerca);
  await page.getByRole("option", { name: voce, exact: true }).click();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("listbox")).toHaveCount(0);
}

async function status(req: APIRequestContext, path: string) {
  return (await req.get(path)).status();
}

const created: string[] = [];
let PAGE = "";
let TITLE = "";
let LINKED = "";

test.describe("wiki personale: condivisione scelta ed esportazione", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req } = await apiAs(playwright, baseURL!, "dev");
    LINKED = uniq("Decisioni del comitato");
    const q = await call<{ page: { id: string } }>(req, "POST", "/api/v1/wiki/pages", {
      title: LINKED,
      body: "- avanti con il piano",
    });
    TITLE = uniq("Piano condiviso");
    const p = await call<{ page: { id: string } }>(req, "POST", "/api/v1/wiki/pages", {
      title: TITLE,
      body: `## Piano\n\nVedi [le decisioni](/profile/wiki/${q.page.id}).`,
    });
    created.push(q.page.id, p.page.id);
    PAGE = p.page.id;
    await req.dispose();
  });

  test.afterAll(async ({ playwright, baseURL }) => {
    const { req } = await apiAs(playwright, baseURL!, "dev");
    for (const id of created) await req.delete(`/api/v1/wiki/pages/${id}`);
    await req.dispose();
  });

  test("il proprietario sceglie persone e gruppi; chi non è scelto non legge", async ({
    page,
    playwright,
    baseURL,
  }) => {
    await login(page, "dev");
    await page.goto(`/profile/wiki/${PAGE}`);
    const box = page.getByTestId("wiki-pagina");
    // Il link a un'altra pagina della wiki resta nell'app.
    await expect(box.locator(".kb-page").getByRole("link", { name: "le decisioni" })).toHaveAttribute(
      "href",
      `/profile/wiki/${created[0]}`,
    );
    await box.getByRole("button", { name: "Condivisione" }).click();
    const panel = page.getByTestId("wiki-condivisione");
    await expect(panel.getByRole("heading", { name: "Con chi è condivisa" })).toBeVisible();
    await expect(panel.getByText("Non è condivisa con persone o gruppi scelti.")).toBeVisible();

    // Il richiedente del portale non si propone.
    const persone = panel.getByRole("combobox", { name: "Persone" });
    await persone.click();
    await page.getByRole("combobox", { name: /^Cerca/ }).fill("Luca");
    await expect(page.getByRole("option", { name: "Luca Neri" })).toHaveCount(0);
    await page.keyboard.press("Escape");

    await aggiungi(persone, "Elena", "Elena Conti");
    await aggiungi(panel.getByRole("combobox", { name: "Gruppi" }), "Sicurezza", "Sicurezza");
    await panel.getByRole("button", { name: "Condividi", exact: true }).click();
    const list = panel.getByRole("list", { name: "Persone e gruppi che la leggono" });
    await expect(list.getByRole("listitem")).toHaveCount(2);
    await expect(list).toContainText("Elena Conti");
    await expect(list).toContainText("Sicurezza");
    await expect(box).toContainText("condivisa con 2 persone o gruppi");

    // Lettura via API: chi è scelto (anche con il gruppo) sì, gli altri no.
    for (const [who, want] of [
      ["arch", 200],
      ["sicurezza", 200],
      ["dev2", 404],
      ["admin", 404],
      ["richiedente", 404],
    ] as const) {
      const { req } = await apiAs(playwright, baseURL!, who);
      expect(await status(req, `/api/v1/wiki/pages/${PAGE}`), `lettura di ${who}`).toBe(want);
      expect(await status(req, `/api/v1/wiki/pages/${PAGE}/export`), `esportazione di ${who}`).toBe(want);
      await req.dispose();
    }
  });

  test("chi la riceve la legge e la esporta, non la modifica", async ({ page }) => {
    await login(page, "arch");
    await page.goto("/profile/wiki");
    const shared = page.getByRole("list", { name: "Condivise con te" });
    const item = shared.getByRole("listitem").filter({ hasText: TITLE });
    await expect(item).toContainText("di Anna Moretti · con te");
    await item.getByRole("link", { name: TITLE }).click();
    const box = page.getByTestId("wiki-pagina");
    await expect(box.getByText("Pagina condivisa da Anna Moretti: puoi leggerla, non modificarla.")).toBeVisible();
    await expect(box.getByRole("button", { name: "Modifica" })).toHaveCount(0);
    await expect(box.getByRole("button", { name: "Condivisione" })).toHaveCount(0);
    const [dl] = await Promise.all([
      page.waitForEvent("download"),
      box.getByRole("link", { name: "Esporta in Markdown" }).click(),
    ]);
    expect(dl.suggestedFilename()).toMatch(/^piano-condiviso-.*\.md$/);
    const md = readFileSync(await dl.path(), "utf8");
    expect(md).toContain(`titolo: "${TITLE}"`);
    expect(md).toContain("## Piano");
  });

  test("esporta tutta la wiki e togli l'accesso", async ({ page, playwright, baseURL }) => {
    await login(page, "dev");
    await page.goto("/profile/wiki");
    const [dl] = await Promise.all([
      page.waitForEvent("download"),
      page.getByRole("link", { name: "Esporta tutta la wiki" }).click(),
    ]);
    expect(dl.suggestedFilename()).toMatch(/^wiki-\d{4}-\d{2}-\d{2}\.zip$/);
    const zip = readFileSync(await dl.path());
    expect(zip.subarray(0, 2).toString()).toBe("PK");
    expect(zip.includes(Buffer.from(`/${TITLE.toLowerCase().replace(/[^a-z0-9]+/g, "-")}.md`))).toBeTruthy();

    await page.goto(`/profile/wiki/${PAGE}`);
    const box = page.getByTestId("wiki-pagina");
    await box.getByRole("button", { name: "Condivisione" }).click();
    const panel = page.getByTestId("wiki-condivisione");
    await panel.getByRole("button", { name: "Togli l'accesso a Elena Conti" }).click();
    await expect(
      panel.getByRole("list", { name: "Persone e gruppi che la leggono" }).getByRole("listitem"),
    ).toHaveCount(1);
    const { req } = await apiAs(playwright, baseURL!, "arch");
    expect(await status(req, `/api/v1/wiki/pages/${PAGE}`)).toBe(404);
    await req.dispose();
  });

  test("a 375 px: pannello di condivisione senza scorrimento orizzontale, axe e target tattili", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, "dev");
    await page.goto(`/profile/wiki/${PAGE}`);
    await page.getByTestId("wiki-pagina").getByRole("button", { name: "Condivisione" }).click();
    await expect(page.getByTestId("wiki-condivisione")).toBeVisible();
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
    await touchTargets(page, "wiki-azioni");
    await touchTargets(page, "wiki-condivisione");
    await page.goto("/profile/wiki");
    await expect(page.getByRole("link", { name: "Esporta tutta la wiki" })).toBeVisible();
    await expectNoHorizontalScroll(page);
  });
});
