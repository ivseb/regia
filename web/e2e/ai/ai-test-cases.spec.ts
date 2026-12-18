// Casi di test dalla story (funzione «casi_test»): i criteri di accettazione si leggono nella
// scheda della story in Markdown; nella scheda «Test», con l'AI accesa, «Proponi casi di test»
// elenca i casi proposti con caselle e titolo modificabile («Modifica» apre precondizioni e passi); «Crea i casi selezionati» li crea
// nello spazio della story con la relazione «verifica», «Scarta» li toglie; la resa delle proposte
// li conta. Senza AI il pulsante non c'è. Anche a 375 px, con axe. Fornitore finto, in
// un'organizzazione creata apposta: niente cambia per gli altri test.
import { test, expect, type APIRequestContext, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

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

let TENANT = "";
let STORY = "";
const CRITERI =
  "- Il bonifico sotto soglia parte subito\n- Sopra soglia chiede la conferma\n- Con IBAN errato mostra l'errore";

async function setAI(req: APIRequestContext, on: boolean) {
  await call(req, "PUT", "/api/v1/ai/settings", { enabled: false });
  if (!on) return;
  const v = await call<{ providers: { id: string }[] }>(req, "GET", "/api/v1/ai/settings");
  for (const p of v.providers) await call(req, "DELETE", `/api/v1/ai/providers/${p.id}`);
  const p = await call<{ id: string }>(req, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Finto e2e" });
  await call(req, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: p.id, model: "finto-approfondito" },
  });
}

async function openTests(page: Page) {
  await page.goto(`/e/${STORY}`);
  await page
    .getByRole("tab", { name: "Test" })
    .or(page.getByRole("button", { name: "Test", exact: true }))
    .first()
    .click();
}

test.describe("Casi di test dalla story", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `aict-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org casi di test AI " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "PUT", "/api/v1/tenant/modules", { modules: { testing: true } });
    await call(req, "POST", "/api/v1/teams", { name: "Web" });
    const story = await call<{ key: string }>(req, "POST", "/api/v1/work/spaces/WEB/items", {
      type: "story",
      title: "Bonifico istantaneo",
      body_text: "Come cliente voglio un bonifico istantaneo.",
      fields: { criteri_accettazione: CRITERI },
    });
    STORY = story.key;
    await setAI(req, false);
    await req.dispose();
  });

  test("i criteri si leggono nella scheda; senza AI non ci sono proposte", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto(`/e/${STORY}`);
    await expect(page.getByText("Criteri di accettazione").first()).toBeVisible();
    await expect(
      page.getByRole("listitem").filter({ hasText: "Sopra soglia chiede la conferma" }).first(),
    ).toBeVisible();
    await openTests(page);
    await expect(page.getByRole("region", { name: "Test" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Proponi casi di test" })).toHaveCount(0);
  });

  test("con l'AI si propongono, si creano e si scartano i casi", async ({ page, playwright, baseURL }) => {
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    await setAI(req, true);
    await req.dispose();
    await login(page, "admin", TENANT);
    await openTests(page);
    const box = page.getByTestId("proposte-casi");
    await box.getByRole("button", { name: "Proponi casi di test" }).click();
    const items = box.getByTestId("proposta-caso");
    await expect(items).toHaveCount(3);
    await expect(box.getByText("1 scartati da Regia")).toBeVisible();
    await expect(items.first().getByRole("textbox")).toHaveValue("Verifica: Il bonifico sotto soglia parte subito");
    await expect(items.first().getByText("confidenza alta")).toBeVisible();

    // Prima com'è, seconda con il titolo cambiato.
    await items.nth(0).getByRole("checkbox").check();
    await items.nth(1).getByRole("checkbox").check();
    await items.nth(1).getByRole("textbox").fill("Sopra soglia serve la conferma con OTP");
    // Precondizioni e passi si cambiano dopo «Modifica».
    await items.nth(1).getByRole("button", { name: "Modifica" }).click();
    await items.nth(1).getByLabel("Precondizioni").fill("Cliente con OTP attivo");
    await items.nth(1).getByLabel("Risultato atteso").first().fill("Chiede il codice OTP");
    await items.nth(1).getByRole("button", { name: "Aggiungi un passo" }).click();
    await items.nth(1).getByLabel("Azione").last().fill("Inserisce un OTP scaduto");
    await items.nth(1).getByRole("button", { name: "Fatto" }).click();
    await expect(items.nth(1).getByText("Cliente con OTP attivo")).toBeVisible();
    await box.getByRole("button", { name: "Crea i casi selezionati (2)" }).click();
    await expect(box.getByText("Creati 2 casi:")).toBeVisible();
    const edited = (await box.getByRole("link").last().textContent())!.trim();
    const { req: api } = await apiAs(playwright, baseURL!, "admin", TENANT);
    const c = await call<{ preconditions: string; step_list: { action: string; expected: string }[] }>(
      api,
      "GET",
      `/api/v1/testing/cases/${edited}`,
    );
    await api.dispose();
    expect(c.preconditions).toBe("Cliente con OTP attivo");
    expect(c.step_list[0].expected).toBe("Chiede il codice OTP");
    expect(c.step_list.at(-1)!.action).toBe("Inserisce un OTP scaduto");
    const coverage = page.getByRole("region", { name: "Test" });
    await expect(coverage.getByText("Sopra soglia serve la conferma con OTP")).toBeVisible();
    await expect(coverage.getByText("Verifica: Il bonifico sotto soglia parte subito").first()).toBeVisible();
    await expect(items).toHaveCount(1);

    // La terza si scarta.
    await items.first().getByRole("checkbox").check();
    await box.getByRole("button", { name: "Scarta", exact: true }).click();
    await expect(box.getByText("1 proposte scartate.")).toBeVisible();
    await expect(items).toHaveCount(0);

    // La resa delle proposte conta gli esiti.
    await page.goto("/configurazione/ai/consumo");
    const row = page.getByTestId("resa-proposte").locator('tr[data-feature="casi_test"]');
    await expect(row).toContainText("Casi di test dalla story");
    await expect(row.locator("td").nth(2)).toHaveText("2"); // accettate
    await expect(row.locator("td").nth(3)).toHaveText("1"); // modificate
  });

  test("a 375 px le proposte non scorrono in orizzontale e passano axe", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, "admin", TENANT);
    await openTests(page);
    const box = page.getByTestId("proposte-casi");
    await box.getByRole("button", { name: /Proponi (casi di test|di nuovo)/ }).click();
    await expect(box.getByTestId("proposta-caso").first()).toBeVisible();
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
  });
});
