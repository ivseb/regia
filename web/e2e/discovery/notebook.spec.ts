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
  await button(page, "Aggiungi materiale").click();
  await button(page, /^Prepara un incontro/).click();
  await desk(page).getByLabel("Con chi").fill("Sara Villa, Acquisti");
  // «Domani» è quello del browser della prova, non quello della macchina che la lancia: vicino a mezzanotte sono diversi.
  const soon = new Date(Date.now() + 86400000)
    .toLocaleString("sv-SE", { timeZone: "Europe/Rome" })
    .replace(" ", "T")
    .slice(0, 16);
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
  await expect(button(page, /^call .*prezzi/)).toBeVisible();
  await shot(page, "04-incontro");
  await shot(page, "04-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  await button(page, /^call .*prezzi/).click();
  await expect(desk(page).getByText("[00:12:40] Sara Villa: Lo stesso fornitore ha due prezzi.")).toBeVisible();
  const download = page.waitForEvent("download");
  await desk(page).getByRole("link", { name: "Scarica l’originale" }).click();
  expect((await download).suggestedFilename()).toBe("call.vtt");

  await button(page, "Incontri e materiale").click();
  await expect(desk(page).getByRole("heading", { name: "In programma" })).toBeVisible();
  // La trascrizione sta con il suo incontro, non sotto il giorno in cui è stata caricata.
  await expect(button(page, /^call .*prezzi/)).toContainText(soon.slice(0, 10).split("-").reverse().join("/"));
  for (const name of ["Carica un file", "Prepara un incontro", "Incolla un testo"])
    await expect(button(page, name)).toBeVisible();
  await expect(button(page, "Aggiungi materiale")).toHaveCount(0);
  await desk(page).getByRole("searchbox").fill("due prezzi");
  await expect(button(page, /Incontro con Sara Villa/)).toHaveCount(0);
  await expect(button(page, /^call .*prezzi/)).toContainText("ha due prezzi");
  await desk(page).getByRole("searchbox").fill("parola mai detta");
  await expect(desk(page)).toContainText("Niente con queste parole");
  await desk(page).getByRole("searchbox").fill("");
  await expect(button(page, /Incontro con Sara Villa/)).toBeVisible();
  await shot(page, "05-materiale");
  await button(page, "Il quadro").click();
  await expect(desk(page).getByTestId("discovery-today")).toContainText("Domani alle");
});

test("Discovery · un file ha la sua data e si legge impaginato @readability", async ({ page }) => {
  const { path } = await newNotebook(page);
  await page.goto(path + "&view=sources");
  await button(page, "Carica un file").click();
  const text =
    "# Appunti\n\n**Che cosa serve**\n- mandare le foto\n- **chi decide?** Fabio aspetta\n\n| Mese | Reclami |\n|---|---|\n| Luglio | 52 |\n";
  await desk(page)
    .getByLabel("Scegli i file")
    .setInputFiles({ name: "Appunti 5 maggio 2025.md", mimeType: "text/markdown", buffer: Buffer.from(text) });
  // Un file solo si apre subito, con la data presa dal nome.
  await expect(desk(page)).toContainText("05/05/2025 · aggiunto da");
  const body = desk(page).getByTestId("discovery-markdown");
  await expect(body.getByRole("heading", { name: "Appunti" })).toBeVisible();
  await expect(body.getByRole("listitem")).toHaveCount(2);
  await expect(body.getByRole("cell", { name: "52" })).toBeVisible();
  await expect(body).not.toContainText("**");
  await button(page, "Cambia la data").click();
  await desk(page).getByLabel("Di che giorno è").fill("2025-05-12");
  await shot(page, "08-data-del-file");
  await shot(page, "08-telefono", 375);
  await button(page, "Salva").click();
  await expect(desk(page)).toContainText("12/05/2025 · aggiunto da");
  // Senza data vale il giorno in cui è stato aggiunto.
  await button(page, "Cambia la data").click();
  await desk(page).getByLabel("Di che giorno è").fill("");
  await button(page, "Salva").click();
  await expect(button(page, "Indica la data")).toBeVisible();
  await expect(desk(page)).not.toContainText("aggiunto da");
  await shot(page, "09-file");
});

test("Discovery · concurrent edits, personal notes and read-only access @readability", async ({ page, browser }) => {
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

  // Il gruppo non vede la nota personale finché l’autore non la condivide.
  await desk(page).getByLabel("Scrivi una nota su questo").fill("Dubbio riservato");
  await desk(page).getByLabel("Visibile solo a te e agli amministratori").check();
  await button(page, "Salva la nota").click();
  await expect(button(page, /^Dubbio riservato/)).toContainText("autore e amministratori");
  await other.reload();
  await expect(desk(other).getByText("Il testo di Anna")).toBeVisible();
  await expect(desk(other).getByText("Dubbio riservato")).toHaveCount(0);
  await button(page, /^Dubbio riservato/).click();
  await button(page, "Condividi con il gruppo").click();
  await desk(page)
    .getByRole("group", { name: "Condividi con il gruppo" })
    .getByRole("button", { name: "Condividi con il gruppo" })
    .click();
  await expect(button(page, "Limita ad autore e amministratori")).toBeVisible();
  await other.reload();
  await button(other, /^Dubbio riservato/).click();
  await expect(desk(other).getByText("Dubbio riservato").last()).toBeVisible();
  await expect(button(other, "Elimina")).toHaveCount(0);

  const reader = await openAs(browser, "pmo", slug, view);
  await expect(desk(reader).getByText("Il testo di Anna")).toBeVisible();
  for (const name of [/^Modifica/, "Aggiungi", "Aggiungi materiale", "Scrivi una nota", "Elimina", "Salva la nota"])
    await expect(button(reader, name)).toHaveCount(0);
  await shot(reader, "07-lettore");
  await reader.context().close();
  await other.context().close();
});

test("Discovery · ordine, ipotesi, eliminazione, archivio e accesso d’ufficio", async ({ page, browser }) => {
  const { path, slug, send } = await newNotebook(page);
  const topic = await send("topic", { rev: 1, notebook: { topic: { title: "Prima cosa" } } });
  await send("topic", { rev: 1, notebook: { topic: { title: "Seconda cosa" } } });
  await send("lead", {
    rev: 1,
    notebook: { lead: { topic_id: topic.id, kind: "idea", title: "Bastano due urgenze", state: "unconfirmed" } },
  });
  await send("source", { kind: "note", title: "Nota da buttare", text: "Nota da buttare", consent: true });
  await page.goto(path);
  await button(page, "Cambia l’ordine").click();
  await button(page, "Sposta su: Seconda cosa").click();
  await expect(button(page, "Sposta su: Seconda cosa")).toBeDisabled();
  await button(page, "Fine").click();
  await expect(desk(page).getByTestId("discovery-topics").getByRole("button", { name: /cosa/ }).first()).toContainText(
    "Seconda cosa",
  );

  await page.goto(path + "&view=home&item=" + topic.id);
  const lead = desk(page).getByTestId("discovery-lead");
  await button(page, /^Non regge/).click();
  await expect(button(page, /^Riapri/)).toBeVisible();
  await expect(lead).toContainText("Non regge");
  await expect(lead).not.toContainText("Non porta a niente");

  await page.goto(path + "&view=sources");
  await button(page, /^Nota da buttare/).click();
  await button(page, "Elimina").click();
  await expect(desk(page)).toContainText("Non si può annullare");
  await button(page, "Elimina").click();
  await expect(button(page, /Torna all’elenco/)).toHaveCount(0);
  await expect(desk(page).getByText("Nota da buttare")).toHaveCount(0);

  // Archiviata si legge tutto e non si cambia niente, finché non si riapre.
  await button(page, "Partecipanti").click();
  await button(page, "Archivia").click();
  await expect(button(page, "Riapri")).toBeVisible();
  for (const view of ["", "&view=home&item=" + topic.id, "&view=sources", "&view=document"]) {
    await page.goto(path + view);
    await expect(desk(page)).toContainText("Archiviata");
    for (const name of [
      "Aggiungi",
      "Aggiungi materiale",
      "Carica un file",
      "Scrivi una nota",
      "Salva la nota",
      "Elimina",
      /^Modifica/,
      /^Riapri/,
    ])
      await expect(button(page, name)).toHaveCount(0);
  }

  // Chi amministra la trova sotto quelle degli altri e la legge senza domande; per cambiarla dice perché, una volta sola.
  const admin = await openAs(browser, "admin", slug, "/discovery");
  await admin.getByTestId("discovery-others").getByText("Come deve evolvere Regia").click();
  await expect(desk(admin)).toContainText("la vedi perché amministri");
  const asked = admin.getByTestId("ufficio-dialogo");
  await expect(asked).toHaveCount(0);
  await button(admin, "Partecipanti").click();
  await shot(admin, "discovery-admin");
  await button(admin, "Riapri").click();
  await expect(asked).toContainText("Questa Discovery è di");
  await shot(admin, "discovery-admin-reason");
  await asked.getByLabel("Perché agisci d'ufficio").fill("Richiesta del titolare");
  await asked.getByRole("button", { name: "Conferma d'ufficio" }).click();
  await button(admin, "Archivia").click();
  await expect(button(admin, "Riapri")).toBeVisible();
  await expect(asked).toHaveCount(0);
  await admin.goto("/discovery");
  await expect(admin.getByTestId("discovery-others")).toBeVisible();
  await shot(admin, "discovery-admin-list");
  await admin.context().close();
});

test("Discovery · chi elimina ciò che sta guardando torna all’elenco, anche se la pagina si rilegge prima", async ({
  page,
}) => {
  const { path, send } = await newNotebook(page);
  const topic = await send("topic", { rev: 1, notebook: { topic: { title: "Cosa da togliere" } } });
  await send("source", { kind: "note", title: "Nota da togliere", text: "Nota da togliere", consent: true });

  // Il server elimina subito, ma la risposta arriva solo dopo che la rilettura ha già tolto la voce.
  let answer = () => {};
  await page.route("**/api/v1/discovery/*", async (route) => {
    if (!/"(source|topic)_delete"/.test(route.request().postData() ?? "")) return route.fallback();
    const response = await route.fetch();
    await new Promise<void>((resolve) => {
      answer = resolve;
      void page.evaluate(() => document.dispatchEvent(new Event("visibilitychange", { bubbles: true })));
    });
    await route.fulfill({ response });
  });
  const removeHere = async () => {
    await button(page, "Elimina").click();
    await button(page, "Elimina").click();
    await expect(desk(page)).toContainText("Questa voce non c’è più");
    answer();
    await expect(desk(page)).not.toContainText("Questa voce non c’è più");
    await expect(page).not.toHaveURL(/item=/);
  };

  await page.goto(path + "&view=sources");
  await button(page, /^Nota da togliere/).click();
  await removeHere();
  await expect(page).toHaveURL(/view=sources/);

  await page.goto(path + "&view=home&item=" + topic.id);
  await expect(desk(page).getByRole("heading", { name: "Cosa da togliere" })).toBeVisible();
  await removeHere();
  await expect(desk(page).getByText("Cosa da togliere")).toHaveCount(0);
});
