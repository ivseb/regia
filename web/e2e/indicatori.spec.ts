// Indicatori configurabili e monitoraggio per eccezione (internal/api/indicatori.go, pages/indicatori/, pages/monitoraggio/):
// il pacchetto di partenza, un indicatore proprio con il suo valore e il suo stato, il parametro mancante detto a parole,
// la modifica delle soglie dalla configurazione e il monitoraggio che mostra solo ciò che è fuori soglia.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "./fixtures";

test("indicatori: pacchetto, valore e stato, soglie dalla configurazione, monitoraggio e 375 px", async ({ page, playwright, baseURL }) => {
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
  await page.goto("/indicatori");
  await expect(page.getByRole("heading", { name: "Indicatori", level: 1 })).toBeVisible();
  const scheda = page.getByTestId("scheda-indicatore").filter({ hasText: nome });
  await expect(scheda).toBeVisible();
  // Stato con colore e testo; il valore e la formula in parole.
  await expect(scheda.getByTestId("stato-indicatore")).toHaveAttribute("data-status", "alert");
  await expect(scheda.getByTestId("stato-indicatore")).toContainText("Allarme");
  await expect(scheda.getByTestId("valore-indicatore")).not.toHaveText("—");
  await expect(scheda.getByTestId("formula-indicatore")).toContainText("Team attivi");
  // Senza misura o senza parametro non si finge di stare bene: lo dice a parole.
  const pentest = page.getByTestId("scheda-indicatore").and(page.locator('[data-key="pentest_scaduti"]'));
  await expect(pentest.getByTestId("stato-indicatore")).toHaveAttribute("data-status", "nodata");
  await expect(pentest.getByTestId("motivo-indicatore")).toContainText("Misura non disponibile");
  const rischio = page.locator('[data-testid="scheda-indicatore"][data-key="prodotti_valutazione_rischio"]');
  await expect(rischio.getByTestId("motivo-indicatore")).toContainText("Da completare");
  await page.screenshot({ path: test.info().outputPath("indicatori-1440.png"), fullPage: true });

  // Il monitoraggio mostra l'indicatore in allarme.
  await page.goto("/monitoraggio");
  await expect(page.getByTestId("monitoraggio-indicatore").filter({ hasText: nome })).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("monitoraggio-1440.png"), fullPage: true });

  // Dalla configurazione si alza la soglia d'allarme: al salvataggio l'indicatore torna nella soglia.
  await page.goto("/configurazione/indicatori");
  const riga = page.locator(`[data-testid="riga-indicatore"][data-key="${chiave}"]`);
  await riga.getByRole("button", { name: "Modifica" }).click();
  await riga.getByTestId("soglia-warn").fill("1000");
  await riga.getByTestId("soglia-alert").fill("1000");
  await riga.getByTestId("salva-indicatore").click();
  await expect(riga.getByRole("status")).toContainText("Salvato");
  await expect(riga.getByTestId("stato-indicatore").first()).toHaveAttribute("data-status", "ok");
  await page.screenshot({ path: test.info().outputPath("configurazione-1440.png"), fullPage: true });

  await page.goto("/monitoraggio");
  await expect(page.getByTestId("monitoraggio-indicatore").filter({ hasText: nome })).toHaveCount(0);

  // A 375 px le pagine non scorrono in orizzontale.
  await page.setViewportSize({ width: 375, height: 812 });
  for (const [url, nomeFile] of [["/indicatori", "indicatori"], ["/monitoraggio", "monitoraggio"], ["/configurazione/indicatori", "configurazione"]]) {
    await page.goto(url);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await page.getByTestId("elenco-indicatori").or(page.getByTestId("elenco-config-indicatori")).or(page.getByText("Solo ciò che è fuori tolleranza")).first().waitFor();
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${nomeFile}-375.png`), fullPage: true });
  }
  await call(req, "DELETE", `/api/v1/indicators/${chiave}`);
});
