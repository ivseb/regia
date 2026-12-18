// Analisi all'invio della richiesta: con l'AI accesa e l'interruttore in Configurazione → AI, dopo
// l'invio dal portale Regia propone la categoria di rischio (fra i valori del campo
// «categoria_rischio» dell'organizzazione) e le applicazioni impattate. Il richiedente non vede
// niente; chi fa l'analisi trova nella scheda Analisi la categoria da accettare o scartare e le
// applicazioni fra gli impatti proposti, segnate «All'invio». Nel form della nuova richiesta la
// categoria proposta ha Accetta e Scarta e il riquadro ricorda le proposte dopo il salvataggio.
// Anche a 375 px, con axe. Fornitore finto, in un'organizzazione creata apposta.
import { test, expect, type APIRequestContext, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, unitaRichiedente } from "../fixtures";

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
const TEXT = "Vogliamo alzare la sicurezza informatica del modulo pagamenti contro le frodi.";

/** Il richiedente invia una richiesta dal portale (bozza e invio, come il form). */
async function submit(req: APIRequestContext, title: string, unit: string): Promise<string> {
  // Nelle organizzazioni nuove l'unità richiedente è obbligatoria all'invio.
  const d = await call<{ id: string }>(req, "POST", "/api/v1/portal/drafts", {
    type: "business_request",
    title,
    data: { description: TEXT, requesting_unit_id: unit },
  });
  return (await call<{ key: string }>(req, "POST", `/api/v1/portal/drafts/${d.id}/submit`)).key;
}

async function openAnalysis(page: Page, key: string) {
  await page.goto(`/e/${key}?scheda=analisi`);
  return page.getByRole("tabpanel", { name: "Analisi" });
}

test.describe("Analisi all'invio della richiesta", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `aiinv2-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org rischio AI " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "PUT", "/api/v1/tenant/modules", { modules: { architecture: true, demand: true } });
    await call(req, "POST", "/api/v1/architecture/applications/import", {
      csv:
        "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
        "FE;Frontend area clienti;alta;no;personali;Web;Area clienti\n" +
        "PAY;Modulo pagamenti;alta;sì;finanziari;Payments;Pagamenti\n",
    });
    // La categoria di rischio dell'organizzazione: un campo a elenco della richiesta.
    await call(req, "POST", "/api/v1/fields", {
      key: "categoria_rischio",
      name: "Categoria di rischio",
      data_type: "enum",
      options: [{ name: "Sicurezza informatica" }, { name: "Continuità operativa" }, { name: "Conformità normativa" }],
    });
    await call(req, "PUT", "/api/v1/fields/categoria_rischio/types/business_request", {});
    // Il richiedente del portale (account già esistente) entra nell'organizzazione.
    await call(req, "POST", "/api/v1/admin/members", {
      email: "richiedente@demo.test",
      display_name: "Richiedente",
      member_type: "requester",
      mode: "create",
    });
    // AI con il fornitore finto e analisi all'invio accesa.
    const p = await call<{ id: string }>(req, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Finto e2e" });
    await call(req, "PUT", "/api/v1/ai/settings", {
      enabled: true,
      submit_analysis: true,
      fast: { provider_id: p.id, model: "finto-rapido" },
      deep: { provider_id: p.id, model: "finto-approfondito" },
    });
    await req.dispose();
  });

  test("dal portale: il richiedente non vede niente, chi analizza accetta la categoria", async ({
    page,
    playwright,
    baseURL,
  }) => {
    const { req: rich } = await apiAs(playwright, baseURL!, "richiedente", TENANT);
    const { req: adm } = await apiAs(playwright, baseURL!, "admin", TENANT);
    const key = await submit(rich, "Pagamenti più sicuri contro le frodi", await unitaRichiedente(adm));
    await adm.dispose();
    // Il richiedente non legge l'esito né le proposte.
    expect((await rich.get(`/api/v1/demand/requests/${key}/ai-intake`)).status()).toBe(403);
    expect((await rich.get(`/api/v1/demand/requests/${key}/ai-impacts`)).status()).toBe(403);
    await rich.dispose();
    await login(page, "richiedente", TENANT);
    await page.goto(`/portale/richieste/${key}`);
    await expect(page.getByRole("heading", { name: "Pagamenti più sicuri contro le frodi" })).toBeVisible();
    await expect(page.getByText("Analisi all'invio", { exact: true })).toHaveCount(0);
    await expect(page.getByText("Sicurezza informatica", { exact: true })).toHaveCount(0);
    await expect(page.getByText("Modulo pagamenti", { exact: true })).toHaveCount(0);

    await login(page, "admin", TENANT);
    const panel = await openAnalysis(page, key);
    const box = panel.getByTestId("analisi-invio");
    const risk = box.getByTestId("categoria-rischio-invio");
    await expect(risk).toContainText("Proposta per Categoria di rischio");
    await expect(risk).toContainText("Sicurezza informatica");
    await expect(box.getByText("Un'applicazione proposta all'invio da decidere")).toBeVisible();
    // L'applicazione proposta all'invio sta fra gli impatti proposti, segnata.
    const item = panel.getByTestId("proposte-impatti").getByTestId("proposta-impatto");
    await expect(item).toHaveCount(1);
    await expect(item).toContainText("Modulo pagamenti");
    await expect(item.getByTestId("origine-invio")).toHaveText("All'invio");

    await risk.getByRole("button", { name: "Accetta Sicurezza informatica come Categoria di rischio" }).click();
    await expect(risk.getByRole("status")).toHaveText("Accettata: il valore è nel campo della richiesta.");
    const el = await call<{ element: { fields: Record<string, unknown> } }>(
      page.request,
      "GET",
      `/api/v1/elements/${key}`,
    );
    expect(el.element.fields.categoria_rischio).toBeTruthy();
  });

  test("nel form della nuova richiesta la categoria si accetta o si scarta", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/richieste/nuova");
    await page.getByLabel("Titolo", { exact: true }).fill("Piano di continuità del frontend");
    await page
      .getByLabel("Bisogno e obiettivo")
      .fill("Serve un piano di continuità operativa per il frontend area clienti.");
    const box = page.getByTestId("assistente-creazione");
    await expect(box.getByTestId("dopo-il-salvataggio")).toBeVisible();
    await box.getByRole("button", { name: "Cerca duplicati e proponi i campi" }).click();
    const risk = box.getByTestId("categoria-rischio-proposta");
    await expect(risk).toContainText("Continuità operativa");
    await risk.getByRole("button", { name: "Scarta Categoria di rischio: Continuità operativa" }).click();
    await expect(risk.getByRole("status")).toHaveText("Scartata");
  });

  test("a 375 px l'analisi all'invio non scorre in orizzontale e passa axe", async ({ page, playwright, baseURL }) => {
    const { req: rich } = await apiAs(playwright, baseURL!, "richiedente", TENANT);
    const { req: adm } = await apiAs(playwright, baseURL!, "admin", TENANT);
    const key = await submit(rich, "Pagamenti sicuri anche di notte", await unitaRichiedente(adm));
    await adm.dispose();
    await rich.dispose();
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, "admin", TENANT);
    const panel = await openAnalysis(page, key);
    await expect(panel.getByTestId("categoria-rischio-invio")).toContainText("Sicurezza informatica");
    await expect(panel.getByTestId("origine-invio")).toBeVisible();
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
  });
});
