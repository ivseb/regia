import { expect, test, type Page } from "@playwright/test";
import { expectNoHorizontalScroll } from "../fixtures";
import { axeSevere } from "../sdlc-regulated-helpers";
import { newNotebook, openAs, turnOffAi, turnOnAi } from "./notebookHelpers";

// Il controllo di accessibilità inserisce uno script nella pagina.
test.use({ bypassCSP: true });

const shot = async (page: Page, name: string, width = 1400) => {
  await page.setViewportSize({ width, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath(name + ".png"), fullPage: true });
};

const call =
  "Ogni pratica passa da quattro uffici\nIl sistema interno non si raggiunge da fuori\nSecondo la direzione: si parte a giugno\nSecondo i tecnici: prima di settembre non si parte\nChi risponde il sabato sera?\nChi paga le foto?";

/** Una Discovery con il quadro già scritto e l'AI accesa. */
async function withPicture(page: Page) {
  const { path, slug, send } = await newNotebook(page);
  await turnOnAi(page, slug);
  await send("source", { rev: 1, kind: "note", title: "Primo incontro", text: call, private: false, consent: true });
  await page.goto(path);
  const start = page.getByTestId("discovery-picture-start");
  await start.getByRole("button", { name: "Fammi il quadro" }).click();
  await start.getByRole("button", { name: "Va bene, procedi" }).click();
  const picture = page.getByTestId("discovery-picture");
  await expect(picture).toContainText("Che cosa blocca", { timeout: 60000 });
  const group = (name: string) => picture.getByRole("button", { name: new RegExp(`^\\d+ ?${name}$`) });
  return { picture, detail: picture.getByTestId("picture-detail"), group, slug, path };
}

test("Discovery · il consenso all’AI dato a una risposta vale anche per il quadro", async ({ page }) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { detail } = await withPicture(page);
  await page.evaluate(() => sessionStorage.clear());
  await page.reload();
  const own = detail.getByTestId("own-words");
  await own.getByLabel("Rispondi con parole tue").fill("partiamo a ottobre");
  await own.getByRole("button", { name: "Fammi vedere" }).click();
  await own.getByRole("button", { name: "Va bene, procedi" }).click();
  await own.getByRole("button", { name: "Conferma e salva", exact: true }).click();
  const sent = page.waitForRequest((r) => !!r.postData()?.includes('"action":"picture"'));
  await page.getByRole("button", { name: "Aggiorna il quadro" }).click();
  await sent;
});

test("Discovery · si risponde con parole proprie e si salva solo dopo aver visto che cosa cambia @readability", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { picture, detail, group } = await withPicture(page);

  const own = detail.getByTestId("own-words");
  await expect(own).toContainText("Prima di salvare ti faccio vedere");
  await shot(page, "31-scheda");
  await own.getByLabel("Rispondi con parole tue").fill("partiamo a ottobre, e quanto costa lo chiediamo a Fabio");
  await own.getByRole("button", { name: "Fammi vedere" }).click();
  const draft = own.getByTestId("talk-draft");
  await expect(draft.getByTestId("talk-change")).toHaveCount(2);
  await expect(draft).toContainText("Domanda per Fabio");
  await expect(group("Da decidere")).toHaveText("1Da decidere");
  expect(await axeSevere(page)).toEqual([]);
  await shot(page, "32-bozza");
  await shot(page, "32-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  // Ciò che non va si dice di nuovo, o si ritocca parola per parola.
  await draft.getByRole("button", { name: "Non è così, mi spiego meglio" }).click();
  await expect(own.getByLabel("Aggiungi o correggi")).toBeFocused();
  await draft.getByRole("button", { name: /^Ritocca: Partiamo/ }).click();
  await draft.getByLabel("Il testo da salvare").fill("Si parte a ottobre");
  await draft.getByRole("button", { name: "Fatto" }).click();
  await draft.getByRole("button", { name: "Conferma e salva 2 cose" }).click();
  await expect(group("Da decidere")).toHaveText("0Da decidere");
  await expect(group("Da chiedere")).toHaveText("3Da chiedere");
  await expect(detail).toContainText("Salvato. Le tue risposte sono anche nel materiale");

  // Una domanda di cui si sa già la risposta si chiude senza mandarla a nessuno.
  await group("Da chiedere").click();
  await detail
    .getByRole("button", { name: /^Ho la risposta/ })
    .first()
    .click();
  const answer = detail.getByTestId("own-words");
  await answer.getByLabel("Rispondi con parole tue").fill("risponde il centralino");
  await shot(page, "33-risposta");
  await answer.getByRole("button", { name: "Fammi vedere" }).click();
  await answer.getByRole("button", { name: "Conferma e salva", exact: true }).click();
  await expect(group("Da chiedere")).toHaveText("2Da chiedere");
  await picture.getByText("Fatte (1)").click();
  await picture.getByRole("button", { name: /Ha una risposta$/ }).click();
  await expect(detail.getByTestId("picture-answered")).toContainText("Risponde il centralino");
  await shot(page, "34-con-risposta");
  await detail.getByRole("button", { name: "Rimettila fra quelle da chiedere" }).click();
  await expect(group("Da chiedere")).toHaveText("3Da chiedere");

  await page.getByRole("button", { name: "Incontri e materiale", exact: true }).click();
  await expect(page.getByTestId("discovery")).toContainText("Risposte di");
});

test("Discovery · se ciò che si salva non chiude il punto si resta lì, senza la bozza già salvata @readability", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { detail, group } = await withPicture(page);
  const own = detail.getByTestId("own-words");
  await own.getByLabel("Rispondi con parole tue").fill("partiamo a ottobre, e quanto costa lo chiediamo a Fabio");
  await own.getByRole("button", { name: "Fammi vedere" }).click();
  const draft = own.getByTestId("talk-draft");
  await draft.getByRole("checkbox", { name: /Partiamo a ottobre/i }).uncheck();
  await draft.getByRole("button", { name: "Conferma e salva", exact: true }).click();
  await expect(own).toContainText("Questo punto però resta aperto");
  await expect(draft).toHaveCount(0);
  await expect(group("Da decidere")).toHaveText("1Da decidere");
  await expect(group("Da chiedere")).toHaveText("3Da chiedere");
  await shot(page, "38-resta-aperto");
  // Da qui si continua: quello che si aggiunge chiude il punto.
  await expect(own.getByLabel("Aggiungi o correggi")).toBeFocused();
  await own.getByLabel("Aggiungi o correggi").fill("partiamo a ottobre");
  await own.getByRole("button", { name: "Fammi vedere" }).click();
  await draft.getByRole("button", { name: /^Conferma e salva/ }).click();
  await expect(group("Da decidere")).toHaveText("0Da decidere");
});

test("Discovery · l’AI continua a lavorare mentre si risponde ad altro o si cambia pagina @readability", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { picture, detail, group, path } = await withPicture(page);
  const own = detail.getByTestId("own-words");
  const notes = picture.getByTestId("reply-notes");
  const box = own.getByLabel("Rispondi con parole tue");

  // Interrompendo, il testo torna nella casella.
  await box.fill("con calma: partiamo a ottobre");
  await own.getByRole("button", { name: "Fammi vedere" }).click();
  await expect(own).toContainText("Puoi passare ad altro");
  await own.getByRole("button", { name: "Interrompi" }).click();
  await expect(box).toHaveValue("con calma: partiamo a ottobre");

  await own.getByRole("button", { name: "Fammi vedere" }).click();
  await expect(own).toContainText("Puoi passare ad altro");
  await shot(page, "41-ci-lavora");
  await group("Da confermare").click();
  await expect(notes).toContainText("Sto leggendo la tua risposta a Quando si parte?");
  await shot(page, "42-altra-voce");
  await shot(page, "42-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  // Ciò che si sta scrivendo su una voce si ritrova tornandoci.
  await detail.getByTestId("own-words").getByLabel("Rispondi con parole tue").fill("un pensiero a metà");
  await page.goto("about:blank");
  await page.goto(path);
  await group("Da confermare").click();
  await expect(notes).toContainText("Tocca a te confermare la risposta a Quando si parte?", { timeout: 20000 });
  await expect(detail.getByTestId("own-words").getByLabel("Rispondi con parole tue")).toHaveValue("un pensiero a metà");
  expect(await axeSevere(page)).toEqual([]);
  await shot(page, "43-pronta");
  await notes.getByRole("button", { name: "Guarda: Quando si parte?" }).click();
  await own
    .getByTestId("talk-draft")
    .getByRole("button", { name: /^Conferma e salva/ })
    .click();
  await expect(group("Da decidere")).toHaveText("0Da decidere");
  await expect(notes).toHaveCount(0);

  // Anche una domanda di «Da chiedere» si ritrova già aperta.
  await group("Da chiedere").click();
  await detail
    .getByRole("button", { name: /^Ho la risposta/ })
    .first()
    .click();
  await own.getByLabel("Rispondi con parole tue").fill("con calma: risponde il centralino");
  await own.getByRole("button", { name: "Fammi vedere" }).click();
  await expect(own).toContainText("Puoi passare ad altro");
  await page.getByRole("button", { name: "Incontri e materiale", exact: true }).click();
  await page.getByRole("button", { name: "Il quadro", exact: true }).click();
  await group("Da chiedere").click();
  await expect(own.getByTestId("talk-draft")).toBeVisible({ timeout: 20000 });
});

test("Discovery · la chat finisce la risposta anche a pannello chiuso, e se l’AI sbaglia il testo resta", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { detail } = await withPicture(page);
  await detail.getByRole("button", { name: "Parliamone" }).click();
  const chat = page.getByTestId("discovery-chat");
  const agree = chat.getByRole("checkbox", { name: /possono andare al servizio AI/ });
  if (await agree.count()) await agree.check();
  const box = chat.getByLabel("La tua domanda, o che cosa avete deciso");
  await box.fill("Parliamone con calma");
  await box.press("Enter");
  await expect(chat.getByRole("button", { name: "Interrompi" })).toBeEnabled();
  await page.reload();
  await page.getByTestId("discovery-guide").click();
  await expect(chat).toContainText("Il punto da cui partirei è questo", { timeout: 20000 });
  await box.fill("Parliamone e rispondi male");
  await box.press("Enter");
  await expect(chat.getByRole("alert")).toBeVisible();
  await expect(chat.getByRole("button", { name: "Riprova", exact: true })).toBeVisible();
  await shot(page, "44-chat-errore");
});

test("Discovery · la chat capisce il punto aperto, prepara le modifiche e le salva la persona @readability", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { detail, group } = await withPicture(page);
  await detail.getByRole("button", { name: "Parliamone" }).click();
  const chat = page.getByTestId("discovery-chat");
  await expect(chat.getByTestId("talk-points")).toContainText("Quando si parte?");
  await shot(page, "35-chat-punto");
  await chat.getByRole("button", { name: "Scegli un punto" }).click();
  await chat.getByLabel("Cerca fra i punti della Discovery").fill("sabato");
  await chat.getByRole("button", { name: "Chi risponde il sabato sera?" }).click();
  await chat.getByRole("button", { name: "Fatto" }).click();
  await chat.getByRole("button", { name: "Togli: Chi risponde il sabato sera?" }).click();
  await chat
    .getByRole("checkbox", { name: /possono andare al servizio AI/ })
    .check()
    .catch(() => undefined);
  const box = chat.getByLabel("La tua domanda, o che cosa avete deciso");
  await box.fill("Parliamone un attimo");
  await box.press("Enter");
  await expect(chat).toContainText("Il punto da cui partirei è questo");
  await expect(chat.getByTestId("talk-draft")).toHaveCount(0);
  await box.fill("Sì, è deciso: si parte a ottobre. Quanto costa lo chiediamo a Fabio");
  await box.press("Enter");
  const draft = chat.getByTestId("talk-draft");
  await expect(draft.getByTestId("talk-change")).toHaveCount(2);
  expect(await axeSevere(page)).toEqual([]);
  await shot(page, "36-chat-bozza");
  await shot(page, "36-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  await draft.getByRole("checkbox", { name: /Domanda per Fabio/ }).uncheck();
  await draft.getByRole("button", { name: "Conferma e salva", exact: true }).click();
  await expect(chat.getByTestId("talk-saved")).toContainText("Hai salvato una cosa");
  await expect(group("Da decidere")).toHaveText("0Da decidere");
  await expect(group("Da chiedere")).toHaveText("2Da chiedere");
  await shot(page, "37-chat-salvata");
});

test("Discovery · con l’AI spenta la risposta si salva così com’è", async ({ page }) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { detail, group, slug } = await withPicture(page);
  await turnOffAi(page, slug);
  await page.reload();
  const own = detail.getByTestId("own-words");
  await expect(own.getByRole("button", { name: "Fammi vedere" })).toHaveCount(0);
  await own.getByLabel("Rispondi con parole tue").fill("Si parte a ottobre");
  await own.getByRole("button", { name: "Salva così com’è" }).click();
  await expect(group("Da decidere")).toHaveText("0Da decidere");
});

test("Discovery · chi può solo leggere fa domande e non trova niente da salvare @readability", async ({
  page,
  browser,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { slug, path } = await withPicture(page);
  const reader = await openAs(browser, "pmo", slug, path);
  await reader.emulateMedia({ colorScheme: "dark" });
  const detail = reader.getByTestId("picture-detail");
  await expect(detail).toContainText("Quando si parte?");
  await expect(detail.getByTestId("own-words")).toHaveCount(0);
  await reader.getByRole("button", { name: "Chiedi", exact: true }).click();
  const chat = reader.getByTestId("discovery-chat");
  await chat
    .getByRole("checkbox", { name: /possono andare al servizio AI/ })
    .check()
    .catch(() => undefined);
  const box = chat.getByLabel("La tua domanda");
  await box.fill("È deciso: si parte a ottobre");
  await box.press("Enter");
  await expect(chat.getByRole("button", { name: "Invia" })).toBeVisible();
  await expect(chat).toContainText("Ho letto");
  await expect(chat.getByTestId("talk-draft")).toHaveCount(0);
  await shot(reader, "38-lettore-scuro");
  await reader.context().close();
});
