// Configurazione per chi non è tecnico (web/src/casa/domande.ts, web/src/casa/indice.ts):
// «Cosa vuoi fare?» con le domande che la persona può portare a termine, sinonimi nella ricerca
// e voci marcate «sola lettura» quando la persona le vede ma non le può modificare.
import { expect, test } from "@playwright/test";
import { login } from "./fixtures";
import { reteFerma } from "./fixtures";

test("l'amministratore trova «Cosa vuoi fare?» e la ricerca capisce i sinonimi", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione");
  const cosa = page.getByRole("region", { name: "Cosa vuoi fare?" });
  await expect(cosa).toBeVisible();
  expect(await cosa.getByRole("listitem").count()).toBeGreaterThanOrEqual(10);
  await expect(cosa.getByTestId("domanda-riprendi")).toContainText("Riprendi");
  // Viene prima dell'elenco per obiettivo.
  const sopra = await cosa.boundingBox();
  const persone = await page.getByTestId("obiettivo-people").boundingBox();
  expect(sopra!.y).toBeLessThan(persone!.y);
  // Nessuna voce in sola lettura per chi ha tutti i permessi.
  await expect(page.getByText("sola lettura", { exact: true })).toHaveCount(0);

  // Ogni domanda porta all'azione.
  await cosa.getByRole("link", { name: /Decidere chi approva/ }).click();
  await expect(page).toHaveURL(/\/configurazione\/chi-approva/);
  await page.goto("/configurazione");
  await page.getByRole("region", { name: "Cosa vuoi fare?" }).getByRole("link", { name: /Coinvolgere un team/ }).click();
  await expect(page).toHaveURL(/\/configurazione\/coinvolgi/);

  // Sinonimi: «chi approva» trova processi e organi, «obbligatorio» i campi.
  await page.goto("/configurazione");
  const cerca = page.getByLabel("Cerca una impostazione");
  await cerca.fill("chi approva");
  await expect(page.getByRole("link", { name: /^Apri Processi/ })).toBeVisible();
  await expect(page.getByRole("link", { name: "Apri Organi e sedute" })).toBeVisible();
  // «Dove metto chi mi sostituisce in ferie?»: la ricerca e la domanda portano alle persone.
  await cerca.fill("sostituto");
  await expect(page.getByRole("link", { name: /^Apri Persone/ })).toBeVisible();
  await cerca.fill("ferie");
  await expect(page.getByRole("link", { name: /^Apri Persone/ })).toBeVisible();
  await page.goto("/configurazione");
  await expect(page.getByRole("region", { name: "Cosa vuoi fare?" }).getByTestId("domanda-sostituisci")).toContainText("Sostituire chi è assente o se ne va");
  await page.getByLabel("Cerca una impostazione").fill("obbligatorio");
  await expect(page.getByRole("link", { name: "Apri Campi personalizzati" })).toBeVisible();
  await cerca.fill("legale");
  await expect(page.getByRole("link", { name: "Apri Applicabilità delle norme" })).toBeVisible();
});

test("chi lavora alle richieste vede in sola lettura ciò che non può cambiare", async ({ page }) => {
  await login(page, "dev");
  await page.goto("/configurazione");
  const cosa = page.getByRole("region", { name: "Cosa vuoi fare?" });
  // Può riprendere una richiesta, non configurare i processi o le persone.
  await expect(cosa.getByTestId("domanda-riprendi")).toBeVisible();
  await expect(cosa.getByTestId("domanda-persona")).toHaveCount(0);
  await expect(cosa.getByTestId("domanda-passaggio")).toHaveCount(0);
  await cosa.getByRole("link", { name: /Riprendere una richiesta/ }).click();
  await expect(page).toHaveURL(/\/richieste/);

  await page.goto("/configurazione");
  // Scorecard e organi si consultano, ma li modifica il governo del portafoglio.
  await expect(page.getByTestId("sola-lettura-scorecard")).toHaveText("sola lettura");
  await expect(page.getByRole("link", { name: "Apri Scorecard e graduatoria (sola lettura)" })).toBeVisible();
  await expect(page.getByTestId("sola-lettura-bodies")).toBeVisible();
  await expect(page.getByTestId("sola-lettura-budget")).toBeVisible();
  // Gli spazi dei documenti li crea chi scrive: niente etichetta.
  await expect(page.getByTestId("sola-lettura-spaces")).toHaveCount(0);

  // Il governo del portafoglio, invece, la scorecard la modifica.
  await login(page, "pmo");
  await page.goto("/configurazione");
  await expect(page.getByRole("link", { name: "Apri Scorecard e graduatoria", exact: true })).toBeVisible();
  await expect(page.getByTestId("sola-lettura-scorecard")).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Cosa vuoi fare?" }).getByTestId("domanda-comitato")).toBeVisible();
});

test.describe("in inglese", () => {
  test.use({ locale: "en-US" });

  test("«What do you want to do?» e sola lettura in inglese", async ({ page }) => {
    await login(page, "dev");
    await page.goto("/configurazione");
    await expect(page.getByRole("region", { name: "What do you want to do?" })).toBeVisible();
    await expect(page.getByTestId("sola-lettura-scorecard")).toHaveText("read-only");
    await page.getByLabel("Search a setting").fill("committee");
    await expect(page.getByRole("link", { name: /^Open .* \(read-only\)$/ }).first()).toBeVisible();
  });
});

test("la palette ⌘K usa i sinonimi dell'indice: «renovate» trova le regole delle vulnerabilità", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione");
  await reteFerma(page); // la scorciatoia si registra a pagina pronta
  await page.keyboard.press("ControlOrMeta+k");
  const dialog = page.getByRole("dialog", { name: "Palette dei comandi" });
  await dialog.getByRole("combobox").fill("renovate");
  await expect(dialog.getByRole("option", { name: /Regole delle vulnerabilità/ })).toHaveCount(1);
  await dialog.getByRole("combobox").fill("sbom");
  await dialog.getByRole("option", { name: /Prepara le vulnerabilità/ }).click();
  await expect(page).toHaveURL(/\/devsecops\/vulnerabilita\/prepara/);
});
