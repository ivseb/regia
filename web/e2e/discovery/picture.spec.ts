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
  "Ogni pratica passa da quattro uffici\nIl sistema interno non si raggiunge da fuori\nSecondo la direzione: si parte a giugno\nSecondo i tecnici: prima di settembre non si parte\nChi risponde il sabato sera?";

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
  await expect(picture).toContainText("In breve", { timeout: 60000 });
  await expect(picture).toContainText("Dove non siete d’accordo");
  await expectNoHorizontalScroll(page);
  expect(await axeSevere(page)).toEqual([]);

  // Ogni frase si può controllare: il nome della fonte apre le parole esatte.
  await picture.getByText("Come funziona oggi").click();
  const fact = picture.getByTestId("picture-fact").filter({ hasText: "quattro uffici" });
  await fact.getByRole("button", { name: "Primo incontro" }).click();
  await expect(fact.getByTestId("picture-quote")).toContainText("«Ogni pratica passa da quattro uffici»");
  await fact.getByRole("button", { name: /^Correggi/ }).click();
  await picture.getByLabel("Il testo giusto").fill("Ogni pratica passa da tre uffici");
  await picture.getByRole("button", { name: "Salva", exact: true }).click();
  const fixed = picture.getByTestId("picture-fact").filter({ hasText: "tre uffici" });
  await expect(fixed).toContainText("Corretto da Anna Neri");

  const insight = picture.getByTestId("picture-insight");
  await expect(insight).toContainText("nessuno l’ha detto");
  await insight.getByText("Da che cosa lo capisco: 2 indizi").click();
  await expect(insight.getByRole("listitem").first()).toBeVisible();
  await insight.getByRole("button", { name: /^No:/ }).click();
  await expect(insight).toContainText("Non verrà riproposta");

  const conflict = picture.getByTestId("picture-conflict");
  await conflict.getByRole("button", { name: /^Scrivi la decisione/ }).click();
  await conflict.getByLabel("prima di settembre non si parte").check();
  await conflict.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(conflict).toContainText("Deciso: è scritto nel documento");

  const gap = picture.getByTestId("picture-gap");
  await gap.getByRole("button", { name: /^Chiedilo a qualcuno/ }).click();
  await gap.getByLabel("A chi").fill("Il centralino");
  await gap.getByRole("button", { name: "Copia e segna come chiesta" }).click();
  await expect(gap).toContainText("Chiesto a Il centralino");
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("Chi risponde il sabato sera?");
  await shot(page, "11-quadro");
  await shot(page, "11-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });

  // Arriva un altro incontro: si aggiorna, e le scelte sono ancora lì.
  await note("Secondo incontro", "Le foto pesano più di quanto si pensava");
  await page.reload();
  await expect(desk(page).getByTestId("discovery-picture-status")).toContainText("C’è un testo nuovo");
  await button(page, "Aggiorna il quadro").click();
  await expect(picture).toContainText("È arrivato materiale nuovo", { timeout: 60000 });
  await picture.getByText("Come funziona oggi").click();
  await expect(fixed).toContainText("Corretto da Anna Neri");
  await expect(insight.filter({ hasText: "Non verrà riproposta" })).toHaveCount(1);

  await picture.getByRole("button", { name: /^Aggiungi al documento: Come funziona oggi/ }).click();
  await expect(fixed).toContainText("Nel documento");
  await button(page, "Documento").click();
  await expect(desk(page)).toContainText("Ogni pratica passa da tre uffici");
  await expect(desk(page).getByTestId("discovery-decision")).toContainText("prima di settembre non si parte");

  // Chi legge vede il quadro ma non trova comandi.
  const reader = await openAs(browser, "pmo", slug, path);
  await expect(reader.getByTestId("discovery-picture")).toContainText("tre uffici");
  for (const name of [/^Correggi/, /^Scrivi la decisione/, /^Chiedilo/, /^Aggiungi al documento/, "Aggiorna il quadro"])
    await expect(button(reader, name)).toHaveCount(0);

  // La chat di Regia conosce la Discovery di chi chiede e porta alla sua pagina.
  const title = await reader.getByRole("heading", { level: 1 }).innerText();
  const { messages } = await call<{ messages: { text: string; refs: { type: string; title: string }[] }[] }>(
    reader.request,
    "POST",
    "/api/v1/ai/ask",
    { question: `Che cosa sappiamo di «${title}»?` },
  );
  expect(messages.at(-1)!.text).toContain("non c’è accordo");
  expect(messages.at(-1)!.refs).toMatchObject([{ type: "discovery", title }]);
  await reader.context().close();
});
