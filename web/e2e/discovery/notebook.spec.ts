import { expect, test, type Page } from "@playwright/test";
import { expectNoHorizontalScroll } from "../fixtures";
import { misuraLeggibilita } from "../readability";
import { newNotebook, openAs } from "./notebookHelpers";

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

test("Discovery · dal primo giorno alle piste, senza AI @readability", async ({ page }) => {
  const { path } = await newNotebook(page);
  await page.goto(path);
  // Il primo giorno si parte dalle domande, non da un elenco vuoto.
  await expect(desk(page)).toContainText("Scrivi le domande a cui volete rispondere");
  await expect(desk(page).getByRole("heading", { name: "Le piste" })).toHaveCount(0);
  await shot(page, "01-primo-giorno");
  for (const title of ["Che cosa è urgente", "Chi scrive la richiesta"]) {
    await desk(page).getByLabel("Nuova cosa da capire").fill(title);
    await desk(page).getByTestId("discovery-topics").getByRole("button", { name: "Aggiungi", exact: true }).click();
    await expect(button(page, new RegExp("^" + title))).toBeVisible();
  }
  await desk(page).getByLabel("Testo della nota").fill("Idee sulle urgenze\nForse basta un tetto per divisione.");
  await button(page, "Salva la nota").click();
  await expect(desk(page).getByText("Nota salvata")).toBeVisible();
  await expect(desk(page).getByLabel("Testo della nota")).toHaveValue("");

  await button(page, /^Che cosa è urgente/).click();
  const leads = desk(page).getByTestId("discovery-lead");
  await desk(page).getByLabel("Nuova pista").fill("Luca Ferri, Portafoglio");
  await desk(page).getByLabel("Nuova pista").press("Enter");
  await expect(leads).toHaveCount(1);
  await button(page, "Com’è andata?").click();
  await button(page, "Mi manda da qualcun altro").click();
  await desk(page).getByLabel("Da chi, o dove?").fill("Il fornitore del gestionale");
  await desk(page).getByLabel("Da chi, o dove?").press("Enter");
  await expect(leads.filter({ hasText: "suggerita da Luca Ferri" }).last()).toContainText(
    "Il fornitore del gestionale",
  );
  await expect(leads.first()).toContainText("Fatto");
  await button(page, "Com’è andata?").click();
  await button(page, "Aspetto una risposta").click();
  await desk(page).getByLabel("Che cosa hai chiesto?").fill("Se registra chi segna un’urgenza");
  await desk(page).getByLabel("Che cosa hai chiesto?").press("Enter");
  await expect(leads.last()).toContainText("In attesa");
  await expect(leads.last()).toContainText("Se registra chi segna un’urgenza");

  await button(page, "Scrivi quello che sapete: Che cosa è urgente").click();
  await desk(page).getByLabel("Quello che sappiamo").fill("Non esiste un criterio scritto.");
  await button(page, "Salva").click();
  await expect(desk(page).getByText("Non esiste un criterio scritto.")).toBeVisible();
  await desk(page).getByRole("combobox", { name: "A che punto siamo" }).click();
  await page.getByRole("option", { name: "Da decidere" }).click();
  await expect(desk(page).getByRole("combobox", { name: "A che punto siamo" })).toContainText("Da decidere");
  await shot(page, "02-cosa-da-capire");
  await shot(page, "02-telefono", 375);
  await page.goBack();
  await expect(desk(page).getByTestId("discovery-today")).toContainText("Da decidere: Che cosa è urgente");
  await shot(page, "03-adesso");
  await shot(page, "03-telefono", 375);
});

test("Discovery · incontro con domande, note, trascrizione e ricerca @readability", async ({ page }) => {
  const { path } = await newNotebook(page);
  await page.goto(path);
  await button(page, "Aggiungi").first().click();
  await button(page, /^Prepara un incontro/).click();
  await desk(page).getByLabel("Con chi").fill("Sara Villa, Acquisti");
  const soon = new Date(Date.now() + 86400000 - new Date().getTimezoneOffset() * 60000).toISOString().slice(0, 16);
  await desk(page).getByLabel("Quando").fill(soon);
  await button(page, "Crea l’incontro").click();
  await expect(desk(page).getByRole("heading", { name: "Incontro con Sara Villa, Acquisti" })).toBeVisible();
  await desk(page).getByLabel("Nuova domanda").fill("Chi sceglie il fornitore?");
  await desk(page).getByLabel("Nuova domanda").press("Enter");
  await expect(desk(page).getByLabel("Chi sceglie il fornitore?", { exact: true })).not.toBeChecked();
  await desk(page).getByLabel("Note dell’incontro").fill("Sceglie la divisione, senza un elenco.");
  await button(page, "Salva le note").click();
  await expect(desk(page).getByText("Salvato", { exact: true })).toBeVisible();
  await desk(page).getByLabel("Chi sceglie il fornitore?", { exact: true }).check();
  await expect(desk(page).getByLabel("Chi sceglie il fornitore?", { exact: true })).toBeChecked();
  await desk(page)
    .getByLabel("Scegli i file")
    .setInputFiles({
      name: "call.vtt",
      mimeType: "text/vtt",
      buffer: Buffer.from(
        "WEBVTT\n\n00:12:40.000 --> 00:12:44.000\n<v Sara Villa>Lo stesso fornitore ha due prezzi.</v>\n",
      ),
    });
  await expect(button(page, /^call\.vtt/)).toBeVisible();
  await shot(page, "04-incontro");
  await shot(page, "04-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  await button(page, /^call\.vtt/).click();
  await expect(desk(page).getByText("[00:12:40] Sara Villa: Lo stesso fornitore ha due prezzi.")).toBeVisible();
  const download = page.waitForEvent("download");
  await desk(page).getByRole("link", { name: "Scarica l’originale" }).click();
  expect((await download).suggestedFilename()).toBe("call.vtt");

  await button(page, "Incontri e materiale").click();
  await expect(desk(page).getByRole("heading", { name: "In programma" })).toBeVisible();
  await desk(page).getByRole("searchbox").fill("due prezzi");
  await expect(button(page, /Incontro con Sara Villa/)).toHaveCount(0);
  await expect(button(page, /^call\.vtt/)).toContainText("ha due prezzi");
  await desk(page).getByRole("searchbox").fill("parola mai detta");
  await expect(desk(page)).toContainText("Niente con queste parole");
  await desk(page).getByRole("searchbox").fill("");
  await expect(button(page, /Incontro con Sara Villa/)).toBeVisible();
  await shot(page, "05-materiale");
  await button(page, "Adesso").click();
  await expect(desk(page).getByTestId("discovery-today")).toContainText("Domani alle");
});

test("Discovery · due persone insieme, note personali e sola lettura @readability", async ({ page, browser }) => {
  const { path, slug, send } = await newNotebook(page);
  const topic = await send("topic", {
    rev: 1,
    notebook: { topic: { title: "Che cosa è urgente", known: "Primo testo" } },
  });
  const view = path + "&view=home&item=" + topic.id;
  await page.goto(view);
  const other = await openAs(browser, "lead", slug, view);
  await button(page, "Modifica: Che cosa è urgente").click();
  await desk(page).getByLabel("Quello che sappiamo").fill("Il testo di Anna");
  await button(other, "Modifica: Che cosa è urgente").click();
  await desk(other).getByLabel("Quello che sappiamo").fill("Il testo di Bruno");
  await button(other, "Salva").click();
  await expect(desk(other).getByText("Il testo di Bruno")).toBeVisible();
  // Chi salva dopo vede il testo dell'altro e non perde il proprio.
  await button(page, "Salva").click();
  await expect(desk(page).getByRole("alert")).toContainText("Il testo di Bruno");
  await expect(desk(page).getByLabel("Quello che sappiamo")).toHaveValue("Il testo di Anna");
  await shot(page, "06-conflitto");
  await button(page, "Tieni il mio testo").click();
  await button(page, "Salva").click();
  await expect(desk(page).getByText("Il testo di Anna")).toBeVisible();
  // Il testo messo da parte si ritrova fra le versioni precedenti.
  await desk(page).getByText("Versioni precedenti").click();
  await desk(page)
    .getByText(/ · Bruno Galli$/)
    .first()
    .click();
  await expect(desk(page).getByText("Il testo di Bruno")).toBeVisible();

  // Una nota personale non la vede nessun altro, finché chi l'ha scritta non la condivide.
  await desk(page).getByLabel("Scrivi una nota su questo").fill("Dubbio riservato");
  await desk(page).getByLabel("La vedo solo io").check();
  await button(page, "Salva la nota").click();
  await expect(button(page, /^Dubbio riservato/)).toContainText("solo tua");
  await other.reload();
  await expect(desk(other).getByText("Il testo di Anna")).toBeVisible();
  await expect(desk(other).getByText("Dubbio riservato")).toHaveCount(0);
  await button(page, /^Dubbio riservato/).click();
  await button(page, "Condividi con il gruppo").click();
  await desk(page)
    .getByRole("group", { name: "Condividi con il gruppo" })
    .getByRole("button", { name: "Condividi con il gruppo" })
    .click();
  await expect(button(page, "Rendi visibile solo a me")).toBeVisible();
  await other.reload();
  await button(other, /^Dubbio riservato/).click();
  await expect(desk(other).getByText("Dubbio riservato").last()).toBeVisible();
  await expect(button(other, "Elimina")).toHaveCount(0);

  const reader = await openAs(browser, "pmo", slug, view);
  await expect(desk(reader).getByText("Il testo di Anna")).toBeVisible();
  for (const name of [/^Modifica/, "Aggiungi", "Scrivi una nota", "Elimina", "Salva la nota"])
    await expect(button(reader, name)).toHaveCount(0);
  await shot(reader, "07-lettore");
  await reader.context().close();
  await other.context().close();
});
