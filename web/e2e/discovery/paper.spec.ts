import { expect, test, type Page } from "@playwright/test";
import { readFile } from "node:fs/promises";
import { call, expectNoHorizontalScroll, login } from "../fixtures";
import { misuraLeggibilita } from "../readability";
import { axeSevere } from "../sdlc-regulated-helpers";
import { newNotebook, openAs, turnOnAi } from "./notebookHelpers";

// Il controllo di accessibilità inserisce uno script nella pagina.
test.use({ bypassCSP: true });

const evidence = process.env.DISCOVERY_EVIDENCE;
const desk = (page: Page) => page.getByTestId("discovery");
const button = (page: Page, name: string | RegExp) =>
  desk(page).getByRole("button", { name, exact: typeof name === "string" });
async function shot(page: Page, name: string, width = 1400) {
  await page.setViewportSize({ width, height: 900 });
  await page.evaluate(() => document.fonts.ready);
  if (evidence) await page.screenshot({ path: `${evidence}/${name}.png`, fullPage: true, animations: "disabled" });
  await expectNoHorizontalScroll(page);
  expect(await page.evaluate(misuraLeggibilita)).toEqual([]);
}

const meeting =
  "Ogni pratica passa da quattro uffici\nIl gestore pratiche si usa solo dagli uffici\nSecondo la direzione: si parte a giugno\nSecondo i tecnici: prima di settembre non si parte\nChi risponde il sabato sera?";

/** Una Discovery con il quadro già scritto e un'applicazione registrata in Architettura. */
async function withPicture(page: Page) {
  const book = await newNotebook(page, "App per i clienti");
  const api = page.request;
  await turnOnAi(page, book.slug);
  await login(page, "admin", book.slug);
  await call(api, "PUT", "/api/v1/tenant/modules", {
    modules: { discovery: true, architecture: true, demand: true, projects: true },
  });
  await call(api, "POST", "/api/v1/architecture/applications", { name: "Gestore pratiche" });
  // Chi scrive guida il suo reparto: lo sponsor è chi guida la direzione sopra.
  const above = await call(api, "POST", "/api/v1/org/units", {
    name: "Direzione clienti",
    kind: "division",
    manager_id: book.members.lead,
  });
  await call(api, "POST", "/api/v1/org/units", {
    name: "Area digitale",
    kind: "department",
    parent_id: above.id,
    manager_id: book.members.dm,
  });
  await login(page, "dm", book.slug);
  await book.send("source", { rev: 1, kind: "note", title: "Primo incontro", text: meeting, consent: true });
  await book.send("picture", { rev: 1, consent: true });
  await expect
    .poll(async () => (await call(api, "GET", "/api/v1/discovery/" + book.id)).picture.state, { timeout: 60000 })
    .toBe("done");
  return book;
}

async function write(page: Page) {
  const start = desk(page).getByTestId("discovery-paper-start");
  await start.getByRole("button", { name: "Scrivi il documento" }).click();
  await start.getByRole("button", { name: "Va bene, procedi" }).click();
  await expect(desk(page).getByTestId("discovery-paper")).toBeVisible({ timeout: 60000 });
}

test("Discovery · il documento si legge, si corregge e diventa una richiesta @readability", async ({
  page,
  browser,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { path, slug } = await withPicture(page);
  await page.goto(path + "&view=document");
  await write(page);
  const paper = desk(page).getByTestId("discovery-paper");
  const part = (title: string) => paper.getByTestId("paper-part").filter({ hasText: title });
  await expect(paper).toContainText("Una cosa da decidere");
  await expect(part("In breve")).toContainText("Perché. Si lavora ancora a mano.");
  await expect(part("Tempi e costi").getByRole("cell", { name: "Entro l’estate" })).toBeVisible();

  // L'applicazione registrata porta con sé ciò che ne sa Architettura; quella nuova dice che non c'è.
  const app = (name: string) => paper.getByTestId("paper-app").filter({ hasText: name });
  await expect(app("Gestore pratiche")).toContainText("da cambiare");
  await app("Gestore pratiche").getByText("Gestore pratiche", { exact: true }).click();
  await expect(app("Gestore pratiche")).toContainText("Non guardato: nessun repository collegato.");
  await expect(app("Gestore pratiche").getByRole("link", { name: "Apri in Architettura" })).toBeVisible();
  // Anche ciò che l'AI ha capito dai testi si corregge, e resta com'è scritto.
  const correct = await openAs(browser, "dm", slug, path + "&view=document");
  const card = correct.getByTestId("paper-app").filter({ hasText: "Gestore pratiche" });
  await card.getByText("Gestore pratiche", { exact: true }).click();
  await card.getByRole("button", { name: /^Modifica/ }).click();
  await desk(correct).getByLabel("Che cosa se ne sa dai testi").fill("Lo usano anche le filiali.");
  await expect(desk(correct).locator("form").getByText("Gestore pratiche", { exact: true })).toBeVisible();
  await shot(correct, "23-applicazione");
  await desk(correct).getByRole("button", { name: "Salva", exact: true }).click();
  await card.getByText("Gestore pratiche", { exact: true }).click();
  await expect(card).toContainText("Lo usano anche le filiali.");
  await correct.context().close();
  await app("App per i clienti").getByText("App per i clienti", { exact: true }).click();
  await expect(app("App per i clienti")).toContainText("Non è registrata.");
  await shot(page, "20-documento");
  expect(await axeSevere(page)).toEqual([]);
  await shot(page, "20-documento-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });

  // Un testo si corregge come testo, una tabella casella per casella.
  await button(page, "Modifica: Aree coinvolte").click();
  await part("Aree coinvolte").getByLabel("Testo").fill("- Assistenza clienti\n- Privacy");
  await part("Aree coinvolte").getByRole("button", { name: "Salva", exact: true }).click();
  await expect(part("Aree coinvolte")).toContainText("Scritto da Anna Neri");
  await button(page, "Modifica: Che cosa ci aspettiamo").click();
  await part("Che cosa ci aspettiamo").getByLabel("Obiettivo").fill("10");
  await shot(page, "21-tabella");
  await part("Che cosa ci aspettiamo").getByRole("button", { name: "Salva", exact: true }).click();
  await expect(part("Che cosa ci aspettiamo").getByRole("cell", { name: "10", exact: true })).toBeVisible();
  await button(page, "Non c’entra: App per i clienti").click();
  await expect(app("App per i clienti")).toHaveCount(0);
  await paper.getByText("Una cosa tolta").click();
  await button(page, "Rimetti: App per i clienti").click();
  await expect(app("App per i clienti")).toHaveCount(1);

  const download = page.waitForEvent("download");
  await button(page, "Scarica in Word").click();
  expect((await readFile(await (await download).path())).subarray(0, 2).toString()).toBe("PK");

  const reader = await openAs(browser, "pmo", slug, path + "&view=document");
  await expect(desk(reader).getByTestId("discovery-paper")).toContainText("Assistenza clienti");
  for (const name of [/^Modifica/, /^Non c’entra/, "Aggiungi una parte", "Crea la richiesta", "Aggiorna il documento"])
    await expect(button(reader, name)).toHaveCount(0);
  await reader.context().close();

  await button(page, "Crea la richiesta").click();
  await shot(page, "22-dove-va");
  await button(page, "Prepara la bozza").click();
  await expect(desk(page).getByRole("heading", { name: "Applicazioni toccate" })).toBeVisible();
  // I dati, il testo e l'invio stanno in una pagina sola; ciò che il documento non dice resta «manca».
  const form = desk(page).getByTestId("request-new");
  await expect(form).toContainText("Si lavora ancora a mano.");
  await expect(form.getByLabel(/^Sponsor/)).toContainText("Bruno Galli");
  await expect(form).toContainText("È responsabile di «Direzione clienti».");
  await expect(form.getByRole("heading", { name: "Perimetro e vincoli" })).toBeVisible();
  await expect(form.getByTestId("request-questions")).toContainText("risponde La direzione");
  await expect(form.getByLabel(/^Richiesta riservata/)).not.toBeChecked();
  await expect(form.getByRole("button", { name: "Crea la richiesta" })).toBeDisabled();
  await form.getByLabel("Data desiderata").fill("2027-06-30");
  await shot(page, "22b-passaggio");
  await shot(page, "22b-telefono", 375);
  expect(await axeSevere(page)).toEqual([]);
  await page.setViewportSize({ width: 1400, height: 900 });
  await form.getByLabel(/^Ho riletto i dati e il testo/).check();
  await form.getByRole("button", { name: "Crea la richiesta" }).click();
  const link = desk(page).locator('.ds-status a[href^="/requests/"]');
  await expect(link).toBeVisible();
  await page.goto((await link.getAttribute("href"))!);
  await expect(page.getByRole("main")).toContainText("Entro l’estate");
  await expect(page.getByRole("cell", { name: "10", exact: true })).toBeVisible();
  const facts = page.getByTestId("cosa-fatti");
  await expect(facts).toContainText("30/06/2027");
  await expect(facts).toContainText("Bruno Galli");
  await expect(facts).toContainText("Da indicare");
  await expect(page.getByTestId("che-cosa-manca")).toContainText("domand");
  await expect(page.getByTestId("nata-da").getByRole("link", { name: /App per i clienti/ })).toBeVisible();
  // Una domanda aperta resta fra le cose che mancano finché qualcuno risponde.
  const question = page.getByTestId("domanda").first();
  await question.getByRole("button", { name: "Rispondi" }).click();
  await question.getByRole("textbox").fill("Il servizio clienti");
  await question.getByRole("button", { name: "Salva" }).click();
  await expect(page.getByTestId("domande-richiesta")).toContainText("Una domanda con risposta");
  await shot(page, "23-richiesta");
  await shot(page, "23-telefono", 375);
  expect(await axeSevere(page)).toEqual([]);
  // Il codice qui non l'ha letto nessuno: la fonte dell'applicazione proposta non deve dire il contrario.
  await page.setViewportSize({ width: 1400, height: 900 });
  await page.goto(page.url().split("?")[0] + "?tab=analysis");
  const main = page.getByRole("main");
  await expect(main).toContainText("Fonti: quanto emerso in Discovery");
  await expect(main).not.toContainText("ricerca nel codice");
  // Le modifiche da fare le riassume l'AI dai requisiti, e si correggono a mano.
  const changes = main.getByTestId("impact-changes");
  await changes.getByRole("button", { name: /^Riassumi le modifiche/ }).click();
  await expect(changes.getByRole("listitem").first()).toContainText("Fare in modo che valga");
  await changes.getByRole("button", { name: /^Modifica/ }).click();
  await changes.or(main.locator("form")).getByLabel("Che cosa cambia").fill("- Rispondere anche all’app");
  await main.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(changes).toContainText("Rispondere anche all’app");
  // L'app che ancora non c'è si vede, e nasce in Architettura solo se qualcuno la registra.
  const cited = main.getByTestId("cited-apps");
  await expect(cited).toContainText("App per i clienti");
  await expect(cited).toContainText("in Architettura non c’è ancora");
  await shot(page, "26-aree-toccate");
  await shot(page, "26-telefono", 375);
  expect(await axeSevere(page)).toEqual([]);
  await page.setViewportSize({ width: 1400, height: 900 });
  await expect(cited).toContainText("serve chi gestisce l’Architettura");
  await expect(main).not.toContainText("All'invio");
  const architect = await openAs(browser, "admin", slug, page.url());
  const theirs = architect.getByRole("main").getByTestId("cited-apps");
  await theirs.getByRole("button", { name: /^Registra App per i clienti/ }).click();
  await shot(architect, "27-registra");
  await theirs.getByRole("button", { name: "È di tutta la società" }).click();
  await theirs.getByRole("button", { name: "Registra", exact: true }).click();
  await expect(theirs).toHaveCount(0);
  await expect(architect.getByTestId("impact-changes")).toHaveCount(2);
  await architect.context().close();
});

test("Discovery · il documento arricchisce una richiesta che c’era già, senza toccarne il testo @readability", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { path } = await withPicture(page);
  const old = await call(page.request, "POST", "/api/v1/demand/requests", {
    title: "App per i clienti dei sinistri",
    description: "La vuole la direzione commerciale.",
  });
  await page.goto(path + "&view=document");
  await write(page);
  await button(page, "Crea la richiesta").click();
  await desk(page)
    .getByRole("button", { name: new RegExp(old.key) })
    .click();
  await expect(desk(page).getByLabel(/^In una richiesta che c’è già/)).toBeChecked();
  await shot(page, "24-richiesta-esistente");
  await button(page, "Prepara la bozza").click();
  await expect(desk(page).getByTestId("request-base")).toContainText("La vuole la direzione commerciale.");
  await expect(desk(page)).toContainText("Che cosa si aggiunge");
  await shot(page, "25-che-cosa-cambia");
  await button(page, "Aggiorna la richiesta").click();
  await desk(page)
    .getByLabel(/^Ho riletto i dati e il testo/)
    .check();
  await button(page, "Aggiorna in Demand").click();
  await expect(button(page, "Aggiorna in Demand")).toHaveCount(0);
  await expect(desk(page)).toContainText("Mandata in Demand");
  const { element } = await call(page.request, "GET", "/api/v1/elements/" + old.key);
  expect(element.title).toBe("App per i clienti dei sinistri");
  expect(element.body_text).toMatch(/^La vuole la direzione commerciale\.\n\nSi lavora ancora a mano/);
});
