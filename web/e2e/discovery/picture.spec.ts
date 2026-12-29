import { expect, test, type Page } from "@playwright/test";
import { call, expectNoHorizontalScroll } from "../fixtures";
import { axeSevere } from "../sdlc-regulated-helpers";
import { newNotebook, openAs, turnOnAi } from "./notebookHelpers";

// Il controllo di accessibilità inserisce uno script nella pagina.
test.use({ bypassCSP: true });

const desk = (page: Page) => page.getByTestId("discovery");
const button = (page: Page, name: string | RegExp) =>
  desk(page).getByRole("button", { name, exact: typeof name === "string" });
const shot = async (page: Page, name: string, width = 1400) => {
  await page.setViewportSize({ width, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath(name + ".png"), fullPage: true });
};

const first =
  "Ogni pratica passa da quattro uffici\nIl sistema interno non si raggiunge da fuori\nSecondo la direzione: si parte a giugno\nSecondo i tecnici: prima di settembre non si parte\nChi risponde il sabato sera?\nChi paga le foto?";

test("Discovery · il quadro mette insieme il materiale e tiene le scelte delle persone @readability", async ({
  page,
  browser,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  const { path, slug, send } = await newNotebook(page);
  await turnOnAi(page, slug);
  const note = (title: string, text: string) =>
    send("source", { rev: 1, kind: "note", title, text, private: false, consent: true });
  await note("Primo incontro", first);
  await page.goto(path);
  await expect(button(page, "Il quadro")).toHaveAttribute("aria-pressed", "true");
  const start = desk(page).getByTestId("discovery-picture-start");
  await expect(start).toContainText("Metti insieme tutto quello che c’è");
  await start.getByRole("button", { name: "Fammi il quadro" }).click();
  await start.getByRole("button", { name: "Va bene, procedi" }).click();
  const picture = desk(page).getByTestId("discovery-picture");
  const group = (name: string) => picture.getByRole("button", { name: new RegExp(`^\\d+ ?${name}$`) });
  const detail = picture.getByTestId("picture-detail");
  await expect(picture).toContainText("Che cosa blocca", { timeout: 60000 });
  await expect(picture).toContainText("Non c’è accordo su quando partire.");
  // Si apre su ciò che aspetta una decisione, e i numeri dicono quanto resta.
  await expect(group("Da decidere")).toHaveAttribute("aria-pressed", "true");
  for (const [name, count] of [
    ["Da decidere", 1],
    ["Da confermare", 1],
    ["Da chiedere", 2],
    ["Sappiamo già", 2],
  ] as const)
    await expect(group(name)).toHaveText(count + name);
  await expectNoHorizontalScroll(page);
  expect(await axeSevere(page)).toEqual([]);
  await shot(page, "11-quadro");
  await shot(page, "11-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });

  await detail.getByLabel("prima di settembre non si parte").check();
  await detail.getByRole("button", { name: "Salva la decisione" }).click();
  await expect(group("Da decidere")).toHaveText("0Da decidere");
  await expect(detail).toContainText("Qui non resta niente da fare");
  await detail.getByRole("button", { name: "Vai a «Da confermare»" }).click();

  await expect(detail).toContainText("nessuno l’ha detto");
  await expect(detail.getByRole("listitem").first()).toBeVisible();
  // Se la risposta la sa qualcun altro, il comando principale è chiederla, con il messaggio già scritto.
  await expect(detail).toContainText("Per saperlo basta chiedere: Esiste già un passaggio che fa questo?");
  await shot(page, "14-da-confermare");
  await shot(page, "14-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  await detail.getByRole("button", { name: "Chiedi a chi lo sa" }).click();
  await expect(detail.getByLabel("Il messaggio")).toHaveValue(
    /^Ciao,\nmi serve un aiuto per «[^]*»:\n- Esiste già un passaggio che fa questo\?\nGrazie!$/,
  );
  await detail.getByLabel("A chi").fill("Fabio Quaranti");
  await expect(detail.getByLabel("Il messaggio")).toHaveValue(/^Ciao Fabio,\n/);
  await shot(page, "15-chiedi");
  await detail.getByRole("button", { name: "Annulla" }).click();
  await detail.getByRole("button", { name: "Non è così" }).click();
  await expect(group("Da confermare")).toHaveText("0Da confermare");

  // Due domande alla stessa persona partono in un messaggio solo, che si può ritoccare.
  await group("Da chiedere").click();
  await expect(detail.getByTestId("picture-gap")).toHaveCount(2);
  await detail.getByLabel("A chi").fill("Marta Riva");
  const message = detail.getByLabel("Il messaggio");
  await expect(message).toHaveValue(
    /^Ciao Marta,\n[^]*- Chi risponde il sabato sera\?\n- Chi paga le foto\?\nGrazie!$/,
  );
  await detail.getByRole("checkbox", { name: "Chi paga le foto?" }).uncheck();
  await expect(message).not.toHaveValue(/Chi paga/);
  await detail.getByRole("checkbox", { name: "Chi paga le foto?" }).check();
  await detail.getByRole("button", { name: "Copia e segna come chiesto" }).click();
  await expect(group("Da chiedere")).toHaveText("0Da chiedere");
  await expect(detail).toContainText("Messaggio copiato");
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain("- Chi paga le foto?");
  await group("Da chiedere").click();
  await picture.getByText("Fatte (1)").click();
  await picture.getByRole("button", { name: /^Marta Riva/ }).click();
  await expect(detail).toContainText("Chiesto a Marta Riva. Si aspetta la risposta.");

  // Ogni frase si può controllare: il nome della fonte apre le parole esatte.
  await group("Sappiamo già").click();
  const fact = picture.getByTestId("picture-fact").filter({ hasText: "quattro uffici" });
  await fact.getByRole("button", { name: "Primo incontro" }).click();
  await expect(fact.getByTestId("picture-quote")).toContainText("«Ogni pratica passa da quattro uffici»");
  await fact.getByRole("button", { name: /^Correggi/ }).click();
  await picture.getByLabel("Il testo giusto").fill("Ogni pratica passa da tre uffici");
  await picture.getByRole("button", { name: "Salva", exact: true }).click();
  const fixed = picture.getByTestId("picture-fact").filter({ hasText: "tre uffici" });
  await expect(fixed).toContainText("Corretto da Anna Neri");

  // Senza materiale nuovo si può riscrivere lo stesso: prima dice che cosa succede, e le scelte restano.
  await expect(button(page, "Aggiorna il quadro")).toHaveCount(0);
  await button(page, "Riscrivi il quadro").click();
  const redo = desk(page).getByRole("group", { name: "Riscrivi il quadro" });
  await expect(redo).toContainText("Decisioni, correzioni e scarti restano");
  await shot(page, "13-riscrivi");
  const id = new URL(page.url()).searchParams.get("id");
  const built = async () =>
    (await call<{ picture: { built: string } }>(page.request, "GET", `/api/v1/discovery/${id}`)).picture.built;
  const before = await built();
  await redo.getByRole("button", { name: "Riscrivi il quadro" }).click();
  await expect.poll(built, { timeout: 60000 }).not.toBe(before);
  await page.reload();
  await expect(button(page, "Riscrivi il quadro")).toBeVisible();
  await expect(group("Da decidere")).toHaveText("0Da decidere");
  await expect(group("Da confermare")).toHaveText("0Da confermare");

  // Arriva un altro incontro: si aggiorna, le scelte sono ancora lì e ciò che è nuovo si riconosce.
  await note("Secondo incontro", "Le foto pesano più di quanto si pensava");
  await page.reload();
  await expect(desk(page).getByTestId("discovery-picture-status")).toContainText("C’è un testo nuovo");
  await button(page, "Aggiorna il quadro").click();
  await expect(picture).toContainText("È arrivato materiale nuovo", { timeout: 60000 });
  await group("Da confermare").click();
  await picture.getByText("Fatte (1)").click();
  await picture.getByRole("button", { name: /passaggio in più.*Non è così$/ }).click();
  await expect(detail).toContainText("Non verrà riproposta");
  await group("Sappiamo già").click();
  await expect(fixed).toContainText("Corretto da Anna Neri");
  await expect(picture.getByTestId("picture-fact").filter({ hasText: "Le foto pesano" })).toContainText("Nuova");

  await picture.getByRole("button", { name: /^Aggiungi al documento: Come funziona oggi/ }).click();
  await expect(fixed).toContainText("Nel documento");
  await button(page, "Documento").click();
  await expect(desk(page)).toContainText("Ogni pratica passa da tre uffici");
  await expect(desk(page).getByTestId("discovery-decision")).toContainText("prima di settembre non si parte");
  // Argomenti, piste e note scritti a mano stanno sotto il documento, e «Scrivi una nota» porta lì.
  await button(page, "Scrivi una nota").click();
  await expect(desk(page).getByLabel("Testo della nota")).toBeFocused();
  await desk(page)
    .getByTestId("discovery-topics")
    .getByRole("button", { name: /Come funziona oggi/ })
    .click();
  await button(page, "← Torna al documento").click();
  await expect(button(page, "Documento")).toHaveAttribute("aria-pressed", "true");

  // Chi legge vede il quadro ma non trova comandi.
  const reader = await openAs(browser, "pmo", slug, path);
  await expect(reader.getByTestId("discovery-picture")).toContainText("Da confermare");
  for (const name of [/Sappiamo già$/, /Da chiedere$/, /Da confermare$/, /Da decidere$/]) {
    await reader.getByTestId("discovery-picture").getByRole("button", { name }).click();
    for (const act of [/^Correggi/, /^Salva la decisione/, /^È giusto/, /^Copia/, /^Aggiungi al documento/])
      await expect(button(reader, act)).toHaveCount(0);
  }
  for (const act of ["Aggiorna il quadro", "Riscrivi il quadro"]) await expect(button(reader, act)).toHaveCount(0);

  // La chat di Regia conosce la Discovery di chi chiede e porta alla sua pagina.
  const title = await reader.getByRole("heading", { level: 1 }).innerText();
  const { messages } = await call<{ messages: { text: string; refs: { type: string; title: string }[] }[] }>(
    reader.request,
    "POST",
    "/api/v1/ai/ask",
    { question: `Che cosa sappiamo di «${title}»?` },
  );
  expect(messages.at(-1)!.text).toContain("accordo su quando partire");
  expect(messages.at(-1)!.refs).toMatchObject([{ type: "discovery", title }]);
  await reader.context().close();
});

test("Discovery · i testi nuovi propongono un’altra frase a chi ha confermato una deduzione @readability", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { path, slug, send } = await newNotebook(page);
  await turnOnAi(page, slug);
  const note = (title: string, text: string) =>
    send("source", { rev: 1, kind: "note", title, text, private: false, consent: true });
  await note("Primo incontro", first);
  await page.goto(path);
  const start = desk(page).getByTestId("discovery-picture-start");
  await start.getByRole("button", { name: "Fammi il quadro" }).click();
  await start.getByRole("button", { name: "Va bene, procedi" }).click();
  const picture = desk(page).getByTestId("discovery-picture");
  const confirm = picture.getByRole("button", { name: /^\d+ ?Da confermare$/ });
  const detail = picture.getByTestId("picture-detail");
  await expect(picture).toContainText("Che cosa blocca", { timeout: 60000 });
  await confirm.click();
  await detail.getByRole("button", { name: "È giusto" }).click();
  await expect(confirm).toHaveText("0Da confermare");

  await note("Secondo incontro", "Le foto pesano più di quanto si pensava");
  await page.reload();
  await button(page, "Aggiorna il quadro").click();
  await expect(picture).toContainText("È arrivato materiale nuovo", { timeout: 60000 });
  await expect(confirm).toHaveText("1Da confermare");
  await confirm.click();
  await expect(detail.getByRole("heading", { level: 2 })).toHaveText(/che oggi nessuno ha nominato/);
  const newer = detail.getByTestId("picture-newer");
  await expect(newer).toContainText("che regga anche ciò che è arrivato dopo");
  expect(await axeSevere(page)).toEqual([]);
  await shot(page, "12-versione-nuova");
  await shot(page, "12-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  await newer.getByRole("button", { name: "Tieni la frase nuova" }).click();
  await expect(confirm).toHaveText("0Da confermare");
  await picture.getByRole("button", { name: /Sappiamo già$/ }).click();
  await expect(
    picture.getByTestId("picture-fact").filter({ hasText: "che regga anche ciò che è arrivato dopo" }),
  ).toBeVisible();
});
