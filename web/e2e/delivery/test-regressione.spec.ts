// Regressione per rischio (ondata B): nella pagina del ciclo «Proponi la regressione» elenca i
// casi con il punteggio e i motivi calcolati da Regia (elemento cambiato nella versione, file in
// comune con il lavoro passato, applicazione dipendente), anche senza AI; si spuntano e si
// aggiungono al ciclo. Con l'AI finta accesa l'ordine e la prima riga vengono dal modello e la
// resa delle proposte li conta. Anche a 375 px, con axe. In un'organizzazione creata apposta.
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
let CYCLE = "";
const K: Record<string, string> = {};

async function setAI(req: APIRequestContext, on: boolean) {
  await call(req, "PUT", "/api/v1/ai/settings", { enabled: false });
  if (!on) return;
  const v = await call<{ providers: { id: string }[] }>(req, "GET", "/api/v1/ai/settings");
  for (const p of v.providers) await call(req, "DELETE", `/api/v1/ai/providers/${p.id}`);
  const p = await call<{ id: string }>(req, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Finto e2e" });
  await call(req, "PUT", "/api/v1/ai/settings", { enabled: true, fast: { provider_id: p.id, model: "finto-rapido" } });
}

const ago = (days: number) => new Date(Date.now() - days * 86_400_000).toISOString().replace(/\.\d+Z$/, "Z");

test.describe("Regressione per rischio", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `rgr-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org regressione " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "PUT", "/api/v1/tenant/modules", { modules: { testing: true } });
    await call(req, "POST", "/api/v1/teams", { name: "Web" });
    await call(req, "POST", "/api/v1/architecture/applications", { name: "Ordini online", code: "ORD" });
    await call(req, "POST", "/api/v1/architecture/applications", { name: "Portale clienti", code: "POR" });
    await call(req, "POST", "/api/v1/architecture/relations", { type: "calls_api", source: "POR", target: "ORD" });
    const story = async (title: string) =>
      (await call<{ key: string }>(req, "POST", "/api/v1/work/spaces/WEB/items", { type: "story", title })).key;
    K.carta = await story("Pagamento con carta");
    K.sconto = await story("Sconto sul totale");
    // 2.0.0 in produzione 20 giorni fa; la carta prima, lo sconto dopo (tocca anche il file della carta).
    const service = { name: "ordini-api", repository: "acme/ordini-api", provider: "github", application: "ORD" };
    await call(req, "POST", "/api/v1/devsecops/releases", {
      format: "regia.devsecops/v1",
      service,
      version: "2.0.0",
      commit: "0".repeat(40),
      environment: "prod",
      at: ago(20),
    });
    await call(req, "POST", "/api/v1/devsecops/commits", {
      format: "regia.devsecops/v1",
      service,
      commits: [
        {
          sha: "a".repeat(40),
          message: `${K.carta} pagamento con carta`,
          at: ago(30),
          files: [{ path: "src/pay/carta.go", additions: 80, deletions: 0 }],
        },
        {
          sha: "b".repeat(40),
          message: `${K.sconto} sconto sul totale`,
          at: ago(5),
          files: [
            { path: "src/ordini/totale.go", additions: 20, deletions: 1 },
            { path: "src/pay/carta.go", additions: 3, deletions: 1 },
          ],
        },
      ],
    });
    const mk = async (title: string, extra: Record<string, unknown>) =>
      (await call<{ key: string }>(req, "POST", "/api/v1/testing/cases", { space: "WEB", title, ...extra })).key;
    K.cSconto = await mk("Totale con lo sconto", { verifies: [K.sconto] });
    K.cCarta = await mk("Pagamento con carta valida", { verifies: [K.carta] });
    K.cPortale = await mk("Ordine dal portale", { application: "POR" });
    CYCLE = (
      await call<{ id: string }>(req, "POST", "/api/v1/testing/cycles", {
        name: "Regressione 2.1",
        application: "ORD",
        version: "2.1.0",
        environment: "collaudo",
      })
    ).id;
    await setAI(req, false);
    await req.dispose();
  });

  test("senza AI Regia propone i casi con i motivi e si aggiungono al ciclo", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto(`/test/cicli/${CYCLE}`);
    const box = page.getByTestId("regressione");
    await expect(box.getByText(/Regia cerca i casi legati/)).toBeVisible();
    await box.getByRole("button", { name: "Proponi la regressione" }).click();
    const items = box.getByTestId("proposta-regressione");
    await expect(items).toHaveCount(3);
    await expect(box.getByText("3 casi proposti.")).toBeVisible();
    await expect(box.getByText("ordini-api: 1 commit dopo l'ultimo rilascio in produzione.")).toBeVisible();
    await expect(items.nth(0)).toContainText(K.cSconto);
    await expect(items.nth(0)).toContainText(`Verifica ${K.sconto} «Sconto sul totale», cambiato in questa versione`);
    await expect(items.nth(1)).toContainText("Verifica lavoro che ha toccato file cambiati adesso: src/pay/carta.go");
    await expect(items.nth(2)).toContainText("Applicazione dipendente: Portale clienti");
    await expect(box.getByText("Ordine e prima riga dall'AI")).toHaveCount(0);

    await items.nth(0).getByRole("checkbox").check();
    await items.nth(1).getByRole("checkbox").check();
    await box.getByRole("button", { name: "Aggiungi al ciclo (2)" }).click();
    await expect(box.getByText(`Aggiunti al ciclo 2 casi: ${K.cSconto}, ${K.cCarta}.`)).toBeVisible();
    await expect(items).toHaveCount(1);
    await expect(
      page.getByRole("region", { name: "Casi pianificati" }).getByText("Pagamento con carta valida"),
    ).toBeVisible();
  });

  test("con l'AI l'ordine e la spiegazione vengono dal modello e contano nella resa", async ({
    page,
    playwright,
    baseURL,
  }) => {
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    await setAI(req, true);
    await req.dispose();
    await login(page, "admin", TENANT);
    await page.goto(`/test/cicli/${CYCLE}`);
    const box = page.getByTestId("regressione");
    await box.getByRole("button", { name: "Ricalcola" }).click();
    const items = box.getByTestId("proposta-regressione");
    await expect(items).toHaveCount(1);
    await expect(box.getByText("Ordine e prima riga dall'AI; sotto, i motivi calcolati da Regia.")).toBeVisible();
    await expect(items.first()).toContainText("Da rieseguire: applicazione dipendente");
    await items.first().getByRole("checkbox").check();
    await box.getByRole("button", { name: "Scarta", exact: true }).click();
    await expect(box.getByText("1 proposte scartate.")).toBeVisible();

    await page.goto("/configurazione/ai/consumo");
    const row = page.getByTestId("resa-proposte").locator('tr[data-feature="regressione"]');
    await expect(row).toContainText("Regressione per rischio");
    await expect(row.locator("td").nth(1)).toHaveText("1"); // create
    await expect(row.locator("td").nth(4)).toHaveText("1"); // scartate
  });

  test("a 375 px la proposta non scorre in orizzontale e passa axe", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, "admin", TENANT);
    await page.goto(`/test/cicli/${CYCLE}`);
    const box = page.getByTestId("regressione");
    await box.getByRole("button", { name: /Proponi la regressione|Ricalcola/ }).click();
    await expect(box.getByText(/casi proposti|Nessun caso da proporre/).first()).toBeVisible();
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
  });
});
