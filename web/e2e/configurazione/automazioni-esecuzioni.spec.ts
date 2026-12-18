// Pagina «Automazioni» della configurazione (docs/automazioni.md): le esecuzioni delle regole con
// l'esito e i filtri, il link all'elemento, le impostazioni dell'organizzazione salvate
// dall'interfaccia, gli ingressi dalla configurazione e dai processi, il telefono a 375 px con axe.
// Ogni test lavora in un'organizzazione propria: le regole e le impostazioni non toccano la demo.
import { test, expect, type APIRequestContext, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, scegli } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

type Violation = { id: string; impact: string; help: string; nodes: { target: string[] }[] };

async function axeSerious(page: Page): Promise<Violation[]> {
  await page.addScriptTag({ path: axePath });
  const all = await page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations.map((v: Violation) => ({
      id: v.id,
      impact: v.impact,
      help: v.help,
      nodes: v.nodes.slice(0, 5).map((n) => ({ target: n.target })),
    }));
  });
  return (all as Violation[]).filter((v) => v.impact === "serious" || v.impact === "critical");
}

/**
 * Un'organizzazione nuova con due regole sulla creazione delle richieste: un commento (applicata) e
 * «Cambia fase» verso Approvazione, che dalla Bozza non ha un passaggio (non applicata).
 */
async function orgWithRuns(
  playwright: Parameters<typeof apiAs>[0],
  baseURL: string,
): Promise<{ slug: string; key: string }> {
  const root = await apiAs(playwright, baseURL, "admin");
  const slug = `auto-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  await createTenant(root.req, "Org automazioni " + slug, slug);
  await root.req.dispose();
  const { req } = await apiAs(playwright, baseURL, "admin", slug);
  const p = await call(req, "GET", "/api/v1/processes/demand_standard");
  const def = p.current;
  def.rules = [
    ...(def.rules ?? []),
    {
      key: "benvenuto",
      name: "Benvenuto",
      on: "create",
      actions: [{ kind: "add_comment", params: { text: "Benvenuta {{chiave}}" } }],
    },
    {
      key: "salto",
      name: "Salto in approvazione",
      on: "create",
      actions: [{ kind: "set_phase", params: { phase: "Approvazione" } }],
    },
  ];
  await call(req, "PUT", "/api/v1/processes/demand_standard/draft", { definition: def, notes: "Automazioni e2e" });
  await call(req, "POST", "/api/v1/processes/demand_standard/publish", { notes: "Automazioni e2e" });
  const r = await call<{ key: string }>(req, "POST", "/api/v1/demand/requests", {
    title: "Richiesta delle automazioni",
    driver: "regulatory",
  });
  await req.dispose();
  return { slug, key: r.key };
}

async function settings(req: APIRequestContext) {
  return call<{ enabled: boolean; run_hour: number; max_per_run: number }>(req, "GET", "/api/v1/automation/settings");
}

test("esecuzioni con esito e filtri, link all'elemento, impostazioni salvate", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, key } = await orgWithRuns(playwright, baseURL!);
  await login(page, "admin", slug);
  await page.goto("/configurazione/automazioni");
  await expect(page.getByRole("heading", { name: "Automazioni", level: 1 })).toBeVisible();

  const runs = page.getByTestId("automazioni-esecuzioni");
  const rows = runs.getByTestId("automazioni-esecuzione");
  await expect(rows.filter({ hasText: "Benvenuto" })).toContainText("Applicata");
  const salto = rows.filter({ hasText: "Salto in approvazione" });
  await expect(salto).toContainText("Non applicata");
  await expect(salto).toContainText("non previsto dal processo");
  await expect(salto).toContainText("quando si crea");

  // Solo quelle da guardare: la regola del commento sparisce.
  await scegli(runs.getByLabel("Esito"), "Da guardare (non applicate ed errori)");
  await expect(page).toHaveURL(/esito=problems/);
  await expect(rows.filter({ hasText: "Benvenuto" })).toHaveCount(0);
  await expect(rows.filter({ hasText: "Salto in approvazione" })).toHaveCount(1);
  // Processo e periodo.
  await scegli(runs.getByLabel("Processo"), "Ciclo di vita della domanda");
  await expect(page).toHaveURL(/processo=demand_standard/);
  await scegli(runs.getByLabel("Periodo"), "Sempre");
  await expect(rows).toHaveCount(1);
  await scegli(runs.getByLabel("Esito"), "Errori");
  await expect(runs.getByTestId("automazioni-vuoto")).toBeVisible();
  await scegli(runs.getByLabel("Esito"), "Non applicate");
  // Dall'esecuzione all'elemento.
  await rows.first().getByRole("link", { name: key }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${key}`));

  // Impostazioni: sospese e con il giro alle 6.
  await page.goto("/configurazione/automazioni");
  const box = page.getByTestId("automazioni-impostazioni");
  const sw = box.getByRole("switch", { name: /Regole a tempo e periodiche accese/ });
  await expect(sw).toBeChecked();
  await sw.uncheck();
  await expect(box.getByRole("status")).toContainText("Sospese");
  await scegli(box.getByLabel("Ora del giro giornaliero"), "06:00");
  await box.getByRole("button", { name: "Salva le impostazioni" }).click();
  await expect(box.getByText("Impostazioni salvate.")).toBeVisible();
  const { req } = await apiAs(playwright, baseURL!, "admin", slug);
  expect(await settings(req)).toMatchObject({ enabled: false, run_hour: 6 });
  await page.reload();
  await expect(page.getByTestId("automazioni-impostazioni").getByRole("switch")).not.toBeChecked();
  await req.dispose();
});

test("ingressi dalla configurazione, dai processi e dall'editor delle regole", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione");
  await page.getByRole("link", { name: /Apri Automazioni/ }).click();
  await expect(page).toHaveURL(/\/configurazione\/automazioni$/);
  await page.goto("/processi");
  await page.getByRole("link", { name: "Automazioni", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Automazioni", level: 1 })).toBeVisible();
  // Chi non amministra i processi non la trova nella configurazione.
  await login(page, "dev");
  await page.goto("/configurazione");
  await expect(page.getByRole("link", { name: /Apri Automazioni/ })).toHaveCount(0);
});

test("sul telefono: nessuno scorrimento laterale e nessuna violazione axe grave", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug } = await orgWithRuns(playwright, baseURL!);
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin", slug);
  await page.goto("/configurazione/automazioni");
  await expect(page.getByTestId("automazioni-esecuzione").first()).toBeVisible();
  await expectNoHorizontalScroll(page);
  expect(await axeSerious(page), "violazioni axe nella pagina delle automazioni").toEqual([]);
});
