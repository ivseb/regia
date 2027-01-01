// «Riporta alla richiesta»: il PM dice «così non si può» dalla scheda del progetto, il business (chi ha aperto la
// richiesta) decide dal portale e sceglie di chiudere; il progetto si annulla e la richiesta si chiude.
// Controllo a schermo a 1440 e 375 px, senza scorrimento orizzontale.
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, uniq } from "../fixtures";
import { projectFromRequest, type Detail } from "../projectFromRequest";

test("ritorno alla richiesta: il progetto riporta, il business chiude dal portale", async ({
  page,
  playwright,
  baseURL,
}, info) => {
  const title = uniq("Archivio dei contratti");
  const { admin, key, project, state } = await projectFromRequest(playwright, baseURL!, title);
  test.skip(!["Pianificazione", "In esecuzione"].includes(state), `la richiesta è in «${state}»`);

  // Il PM (qui l'amministratore) riporta la richiesta dalla scheda del progetto.
  await login(page, "admin");
  await page.goto(`/e/${project}`);
  const sez = page.getByTestId("ritorno-richiesta");
  await expect(sez).toBeVisible();
  await sez.getByTestId("ritorno-apri").click();
  const form = sez.getByTestId("ritorno-form");
  await form.getByTestId("ritorno-motivo").fill("Il fornitore non consegna entro giugno");
  await form.getByTestId("ritorno-alternativa").first().getByRole("textbox").first().fill("Consegna in due rilasci");
  await page.screenshot({ path: `test-results/ritorno-form-${info.project.name}.png` });
  await form.getByTestId("ritorno-invia").click();
  // L'avviso «in attesa» è uno stato: sta in cima alla Panoramica, fuori dalla sezione «Richiesta e budget» in fondo.
  await expect(page.getByTestId("ritorno-attesa")).toContainText("In attesa della decisione del business");
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1440, height: 900 });

  // Il business decide dal portale: chiude.
  await login(page, "richiedente");
  await page.goto(`/portal/requests/${key}`);
  const box = page.getByTestId("portale-ritorno");
  await expect(box).toContainText("Il fornitore non consegna entro giugno");
  await box.getByTestId("ritorno-scelta-close").check();
  await box.getByTestId("ritorno-nota").fill("Non ha più senso senza la scadenza di giugno");
  await page.screenshot({ path: `test-results/ritorno-portale-${info.project.name}.png` });
  await box.getByTestId("ritorno-decidi").click();
  await expect(page.getByTestId("portale-ritorno-deciso")).toContainText("Il business ha scelto di chiudere");
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  expect((await call<Detail>(admin, "GET", `/api/v1/elements/${project}`)).element.state).toBe("Annullato");
});
