// Configurazione per oggetto: la pagina «Progetto» in sola lettura (fasi e cancelli, chi approva, documenti,
// valutazioni, organi, status report, con «Modifica» verso le pagine di oggi) e la ricerca della
// Configurazione nei contenuti («cancello» trova la regola dei cancelli di fase; chi non può modificarla
// legge a chi chiedere).
import { test, expect } from "@playwright/test";
import { expectNoHorizontalScroll, login, scegli } from "../fixtures";

test("Progetto: un quadro in sola lettura con «Modifica» verso le pagine di oggi", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione/progetto");
  await expect(page.getByRole("heading", { level: 1, name: "Progetto" })).toBeVisible();
  await expect(page.getByTestId("config-progetto-intro")).toContainText("Qui si legge soltanto");

  // Fasi: il modello da cui parte un progetto, con i cancelli segnati.
  const fasi = page.getByTestId("progetto-fasi");
  await expect(fasi.getByTestId("progetto-modello-predefinito")).toContainText("Un progetto nuovo parte dal modello");
  await expect(fasi.getByText("con cancello").first()).toBeAttached();
  await expect(fasi.getByTestId("progetto-fasi-modifica")).toHaveAttribute("href", "/configurazione/modelli-di-piano");

  // Chi approva: il cancello di fase con i suoi passi e il collegamento alla regola.
  const approva = page.getByTestId("progetto-approva");
  await expect(approva.getByTestId("progetto-iter-project_gate")).toContainText("Cancelli di fase dei progetti");
  await expect(approva.getByTestId("progetto-iter-project_gate")).toContainText("Passo 1");
  await expect(approva.getByTestId("progetto-approva-modifica")).toHaveAttribute(
    "href",
    /\/configurazione\/chi-approva#chi-approva-/,
  );

  // Gli altri blocchi ci sono, ognuno con la sua pagina.
  await expect(page.getByTestId("progetto-documenti-modifica")).toHaveAttribute(
    "href",
    "/configurazione/piano-documentale",
  );
  await expect(page.getByTestId("progetto-valutazioni-modifica")).toHaveAttribute(
    "href",
    "/configurazione/valutazioni",
  );
  await expect(page.getByTestId("progetto-organi-modifica")).toHaveAttribute("href", "/governance");
  await expect(page.getByTestId("progetto-report-modifica")).toHaveAttribute("href", "/configurazione/avanzamento");
  await expect(page.getByTestId("progetto-report-dati")).toContainText("Periodicità");

  // «Modifica» porta davvero alla regola, nel punto giusto.
  await approva.getByTestId("progetto-approva-modifica").click();
  await expect(page).toHaveURL(/\/configurazione\/chi-approva#chi-approva-/);
  await expect(page.getByTestId("chi-approva-politica").first()).toBeVisible();
  // La regola dell'ancora si apre da sola; le altre restano righe chiuse.
  const regola = page.locator(new URL(page.url()).hash);
  await expect(regola.getByTestId("chi-approva-apri")).toHaveAttribute("aria-expanded", "true");
  await expect(regola.getByTestId("chi-approva-soglia").first()).toBeVisible();

  // Sul telefono la pagina non scorre di lato.
  await page.setViewportSize({ width: 375, height: 800 });
  await page.goto("/configurazione/progetto");
  await expect(page.getByTestId("progetto-fasi")).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("Configurazione: «Capire come funziona un progetto qui» e la voce dell'indice portano alla pagina", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/configurazione");
  // «Altre N domande» c'è solo con più di sei domande: prima si aspetta che la sezione ci sia.
  await expect(page.getByRole("region", { name: "Cosa vuoi fare?" })).toBeVisible();
  if (await page.getByTestId("cosa-fare-altre").isVisible()) await page.getByTestId("cosa-fare-altre").click();
  await page.getByTestId("domanda-progetto").getByRole("link").click();
  await expect(page).toHaveURL(/\/configurazione\/progetto$/);
  await page.goto("/configurazione");
  await page.getByRole("searchbox", { name: /Cerca/ }).fill("come funziona un progetto");
  await expect(page.getByRole("link", { name: /^Apri Progetto/ })).toBeVisible();
});

test("Ricerca nei contenuti: «cancello» trova la regola dei cancelli di fase", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione");
  await page.getByRole("searchbox", { name: /Cerca/ }).fill("cancello");
  const hit = page
    .getByTestId("config-contenuti")
    .getByTestId("contenuto-policy")
    .filter({ hasText: "Cancelli di fase" })
    .first();
  await expect(hit).toContainText("Cancelli di fase dei progetti");
  await hit.getByRole("link").click();
  await expect(page).toHaveURL(/\/configurazione\/chi-approva#chi-approva-/);
  await expect(page.getByTestId("chi-approva-politica").first()).toBeVisible();
});

test("Ricerca nei contenuti: chi non può modificare legge a chi chiedere", async ({ page }) => {
  await login(page, "dev");
  await page.goto("/configurazione");
  await page.getByRole("searchbox", { name: /Cerca/ }).fill("cancello");
  const hit = page
    .getByTestId("config-contenuti")
    .getByTestId("contenuto-policy")
    .filter({ hasText: "Cancelli di fase" })
    .first();
  await expect(hit).toContainText("sola lettura");
  await expect(hit.getByTestId("contenuto-gestisce")).toContainText(/Lo gestisc/);
  await expectNoHorizontalScroll(page);
});

test("Chi approva distingue e riordina le fasi senza cambiare la regola generale", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione/progetto");
  await page.getByTestId("progetto-approva-modifica").click();
  await expect(page).toHaveURL(/chi-approva#chi-approva-/);
  const policy = page.locator(new URL(page.url()).hash);
  await policy.getByRole("button", { name: "Modifica", exact: true }).click();
  const phases = policy.getByTestId("gate-policy").getByRole("combobox");
  const rows = policy.getByTestId("chi-approva-soglia");
  const before = await rows.count();
  await scegli(phases, "Analisi tecnica");
  await scegli(phases, "Deployment");
  await expect(rows).toHaveCount(before + 2);
  await expect(rows.first().getByTestId("cond-frase")).toContainText("Deployment");
  const independent = rows.first().getByTestId("gate-independent").first();
  await independent.check();
  await expect(rows.first().getByTestId("chi-approva-modo").first().getByRole("radio").last()).toBeChecked();
  await rows.first().getByRole("button", { name: "Sposta dopo la regola 1" }).click();
  await expect(rows.first().getByTestId("cond-frase")).toContainText("Analisi tecnica");
  await expect(rows.nth(1).getByTestId("gate-independent").first()).toBeChecked();
  await expect(rows.last().getByTestId("chi-approva-condizione")).toHaveCount(0);
  await expect(policy.getByTestId("chi-approva-cambia")).toContainText("Analisi tecnica");
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
});
