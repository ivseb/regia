// Valutazioni sul progetto e sul work package (docs/development/project-assessments.md): il modello
// «Demand snello, valutazioni nel progetto» dal primo avvio guidato, la regola del work package che apre
// le valutazioni per applicazione e il cancello del progetto che aspetta che siano chiuse.
// Non si applica al tenant demo condiviso (lì le valutazioni restano sulla richiesta): il test crea
// un'organizzazione nuova e ci passa.
import { createRequire } from "node:module";
import { test, expect, type Page } from "@playwright/test";
import { call, expectNoHorizontalScroll, login } from "../fixtures";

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

type El = { id: string; key: string };

test.describe.configure({ mode: "serial" });

test.describe("valutazioni nel progetto", () => {
  let slug = "";
  let wp: El;
  let project: El;

  test("il modello dal primo avvio, la regola del work package e il cancello del progetto", async ({ page }) => {
    const me = await login(page, "admin");
    const id = Date.now().toString(36) + Math.floor(Math.random() * 1e4).toString(36);
    slug = `snello-${id}`;
    const created = await page.request.post("/api/v1/platform/tenants", {
      data: { name: `Snello ${id}`, slug, company: false },
    });
    expect(created.ok(), `creazione organizzazione: ${created.status()}`).toBeTruthy();
    await login(page, "admin", slug);

    // «Inizia da qui» → Modelli: anteprima con i tipi di valutazione e le nuove versioni dei processi.
    await page.goto("/settings/setup?tab=models");
    const scheda = page.getByTestId("modello-lean_demand");
    await expect(scheda).toContainText("Demand snello, valutazioni nel progetto");
    await scheda.getByRole("button", { name: "Vedi cosa crea" }).click();
    const anteprima = page.getByTestId("modello-anteprima");
    await expect(anteprima).toContainText("Tipi di valutazione");
    await expect(anteprima).toContainText("Security review dell'applicazione");
    await expect(anteprima).toContainText("Nuove versioni dei processi");
    await page.getByTestId("modello-applica").click();
    await page.getByTestId("modello-conferma").click();
    await expect(page.getByTestId("modello-applicato")).toBeVisible();

    // Un progetto con due work package su applicazioni diverse (dati via API).
    const self = (await call(page.request, "GET", "/api/v1/me")).active_tenant.member_id ?? me.active_tenant?.member_id;
    await call(page.request, "POST", "/api/v1/teams", { name: "Web", lead_id: self });
    await call(page.request, "POST", "/api/v1/architecture/applications/import", {
      csv: "codice,nome,team,criticita\nCRM,CRM clienti,Web,alta\nSITO,Sito pubblico,Web,bassa\n",
    });
    const apps: Record<string, string> = {};
    for (const a of (await call(page.request, "GET", "/api/v1/architecture/applications")).items) apps[a.code] = a.id;
    const team = (await call(page.request, "GET", "/api/v1/teams")).items.find(
      (x: { name: string }) => x.name === "Web",
    ).id;
    project = await call(page.request, "POST", "/api/v1/projects", { title: "Nuovo CRM", template: "mixed" });
    const item = (title: string, app: string) =>
      call<El>(page.request, "POST", `/api/v1/projects/${project.key}/items`, {
        kind: "work_package",
        title,
        delivery_mode: "agile",
        team_id: team,
        application_id: apps[app],
        estimate_effort_days: 5,
      });
    wp = await item("CRM", "CRM");
    const site = await item("Sito", "SITO");
    for (const w of [wp, site])
      await call(page.request, "POST", `/api/v1/elements/${w.id}/transitions`, { to: "Proposto" });

    // La regola «entra in Proposto» ha aperto le valutazioni del work package: si vedono nella sua scheda.
    await page.goto(`/e/${wp.key}?tab=assessments`);
    const sezione = page.getByRole("region", { name: "Valutazioni" });
    await expect(sezione).toContainText("Security review dell'applicazione");
    await expect(sezione).toContainText("Design review dell'applicazione");
    await expect(sezione).toContainText("CRM clienti");

    // Il progetto le raccoglie tutte e non parte finché sono aperte.
    await page.goto(`/e/${project.key}?tab=assessments`);
    await expect(page.getByRole("region", { name: "Valutazioni" })).toContainText(
      "3 obbligatorie aperte sui work package",
    );
    const r = await page.request.post(`/api/v1/elements/${project.id}/transitions`, { data: { to: "In esecuzione" } });
    expect(r.status()).toBe(422);
    // Il motivo dice quante ne mancano, invece della regola generica.
    expect(await r.text()).toMatch(/Mancano \d+ valutazioni obbligatorie/);
  });

  test("a 375 px: la scheda delle valutazioni del work package senza scorrimento orizzontale e con axe pulito", async ({
    page,
  }) => {
    test.skip(!slug, "serve il test precedente");
    await page.setViewportSize({ width: 375, height: 800 });
    await login(page, "admin", slug);
    await page.goto(`/e/${wp.key}?tab=assessments`);
    await expect(page.getByRole("region", { name: "Valutazioni" })).toContainText("Security review dell'applicazione");
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
    await page.goto(`/e/${project.key}?tab=assessments`);
    await expect(page.getByRole("region", { name: "Valutazioni" })).toContainText(
      "obbligatorie aperte sui work package",
    );
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
  });
});
