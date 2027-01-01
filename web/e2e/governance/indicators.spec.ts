// Indicatori configurabili e monitoraggio per eccezione (internal/api/report/indicators.go, pages/indicators/, pages/monitoring/):
// il pacchetto di partenza, un indicatore proprio con il suo valore e il suo stato, il parametro mancante detto a parole,
// la modifica delle soglie dalla configurazione e il monitoraggio che mostra solo ciò che è fuori soglia.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, networkStalled, uniq } from "../fixtures";
import { addPerson, newOrganization } from "../sdlc-regulated-helpers";

test("indicatori: pacchetto, valore e stato, soglie dalla configurazione, monitoraggio e 375 px", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const nome = uniq("Team attivi");
  const chiave = `team_${Date.now().toString(36)}`;
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/indicators/starter");
  // Un indicatore proprio: i team attivi, con soglia d'allarme a zero, così nel monitoraggio compare di sicuro.
  await call(req, "POST", "/api/v1/indicators", {
    key: chiave,
    name: nome,
    aggregate: "count",
    unit: "count",
    period: "now",
    direction: "lower_better",
    target: 0,
    warn: 0,
    alert: 0,
    numerator: { measure: "team", params: {} },
  });
  await call(req, "POST", "/api/v1/indicators/pentest_scaduti/compute");

  await login(page, "admin");
  await page.goto("/indicators");
  await expect(page.getByRole("heading", { name: "Indicatori", level: 1 })).toBeVisible();
  const scheda = page.getByTestId("scheda-indicatore").filter({ hasText: nome });
  await expect(scheda).toBeVisible();
  // Stato con colore e testo; il valore e la formula in parole.
  await expect(scheda.getByTestId("stato-indicatore")).toHaveAttribute("data-status", "alert");
  await expect(scheda.getByTestId("stato-indicatore")).toContainText("Allarme");
  await expect(scheda.getByTestId("valore-indicatore")).not.toHaveText("—");
  await expect(scheda.getByTestId("formula-indicatore")).toContainText("Team attivi");
  // Senza parametro non si finge di stare bene: lo dice a parole.
  const rischio = page.getByTestId("indicatori-senza-dati").locator('[data-key="prodotti_valutazione_rischio"]');
  await expect(rischio).toContainText("Da completare");
  await page.screenshot({ path: test.info().outputPath("indicatori-1440.png"), fullPage: true });

  // Il monitoraggio mostra l'indicatore in allarme.
  await page.goto("/monitoring");
  await expect(page.getByTestId("monitoraggio-indicatore").filter({ hasText: nome })).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("monitoraggio-1440.png"), fullPage: true });

  // Dalla configurazione si alza la soglia d'allarme: al salvataggio l'indicatore torna nella soglia.
  await page.goto("/settings/indicators");
  const riga = page.locator(`[data-testid="riga-indicatore"][data-key="${chiave}"]`);
  await riga.getByRole("button", { name: "Modifica" }).click();
  await riga.getByTestId("soglia-warn").fill("1000");
  await riga.getByTestId("soglia-alert").fill("1000");
  await riga.getByTestId("salva-indicatore").click();
  await expect(riga.getByRole("status")).toContainText("Salvato");
  await expect(riga.getByTestId("stato-indicatore").first()).toHaveAttribute("data-status", "ok");
  await page.screenshot({ path: test.info().outputPath("configurazione-1440.png"), fullPage: true });

  await page.goto("/monitoring");
  await expect(page.getByTestId("monitoraggio-indicatore").filter({ hasText: nome })).toHaveCount(0);

  // A 375 px le pagine non scorrono in orizzontale.
  await page.setViewportSize({ width: 375, height: 812 });
  for (const [url, nomeFile] of [
    ["/indicators", "indicatori"],
    ["/monitoring", "monitoraggio"],
    ["/settings/indicators", "configurazione"],
  ]) {
    await page.goto(url);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await page
      .getByTestId("elenco-indicatori")
      .or(page.getByTestId("elenco-config-indicatori"))
      .or(page.getByText("Solo ciò che è fuori tolleranza"))
      .first()
      .waitFor();
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${nomeFile}-375.png`), fullPage: true });
  }
  await call(req, "DELETE", `/api/v1/indicators/${chiave}`);
});

test("indicatori: chi segue le richieste non trova quelli della sicurezza", async ({ page, playwright, baseURL }) => {
  const root = await apiAs(playwright, baseURL!, "admin");
  const { slug } = await newOrganization(root.req);
  const { req } = await apiAs(playwright, baseURL!, "admin", slug);
  await addPerson(req, "dm@demo.test", "Sara Villa", ["editor"]);
  await call(req, "POST", "/api/v1/indicators/critiche_aperte/compute");
  const tabs = page.getByRole("navigation", { name: "Cruscotto" });

  await login(page, "admin", slug);
  await page.goto("/indicators");
  await expect(page.locator('[data-testid="scheda-indicatore"][data-key="critiche_aperte"]')).toBeVisible();
  await expect(page.getByTestId("indicatori-senza-dati")).toContainText("Team con un referente di sicurezza");

  // Senza progetti non c'è niente da seguire: le due schede non ci sono.
  await login(page, "dm", slug);
  await page.goto("/dashboard");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await networkStalled(page);
  await expect(tabs).toHaveCount(0);

  await call(req, "POST", "/api/v1/projects", { title: "Rinnovo del portale", template: "agile", no_phases: true });
  await call(req, "POST", "/api/v1/indicators/progetti_fuori_tolleranza/compute");
  await page.reload();
  await tabs.getByRole("link", { name: "Indicatori" }).click();
  await expect(page.getByTestId("scheda-indicatore")).toHaveCount(1);
  await expect(page.getByTestId("scheda-indicatore")).toContainText("Progetti fuori tolleranza");
  await page.screenshot({ path: test.info().outputPath("indicatori-richieste.png"), fullPage: true });
});
