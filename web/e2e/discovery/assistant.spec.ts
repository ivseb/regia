import { expect, test, type Page } from "@playwright/test";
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

const transcript = [
  "WEBVTT",
  "",
  "00:01:05.000 --> 00:01:12.000",
  "Marta: Compilare il modulo richiede mezza giornata di lavoro.",
  "",
  "00:04:30.000 --> 00:04:38.000",
  "Marta: Secondo me nessuno legge davvero le motivazioni.",
  "",
  "00:12:40.000 --> 00:12:50.000",
  "Marta: Chiedi a Sergio Donati perché il criterio è sparito.",
  "",
  "00:15:10.000 --> 00:15:20.000",
  "Marta: Chi decide quando una richiesta diventa urgente?",
].join("\n");

test("Discovery · la lettura propone, le persone decidono @readability", async ({ page, browser }) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { id, path, slug, send } = await newNotebook(page);
  await turnOnAi(page, slug);
  const topic = await send("topic", { rev: 1, notebook: { topic: { title: "Chi scrive la richiesta" } } });
  const source = await send("source", {
    kind: "minutes",
    title: "Call con i Sinistri",
    text: transcript,
    consent: true,
    notebook: { material: { area: "Sinistri", topic_id: topic.id } },
  });
  await page.goto(path + "&view=sources&item=" + source.id);
  await expect(desk(page)).toContainText("Compilare il modulo richiede mezza giornata");
  await button(page, /Leggi e dimmi che cosa ne esce/).click();
  // La prima volta si dice che cosa succede ai testi, e si può rinunciare.
  await expect(desk(page)).toContainText("vanno al servizio AI scelto dalla tua organizzazione");
  await button(page, "Va bene, procedi").click();
  const findings = desk(page).getByTestId("discovery-finding");
  await expect(findings).toHaveCount(4);
  await expect(desk(page)).toContainText("Restano 4 cose da controllare");
  await shot(page, "20-proposte");
  await shot(page, "20-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  expect(await axeSevere(page)).toEqual([]);

  const about = (text: string) => findings.filter({ hasText: text });
  await about("mezza giornata")
    .getByRole("button", { name: /^Leggi al minuto/ })
    .click();
  await expect(desk(page).locator("mark[data-focus]")).toContainText("Compilare il modulo richiede mezza giornata");
  await button(page, "Che cosa ne è uscito").click();
  await about("mezza giornata")
    .getByRole("button", { name: /^Correggi/ })
    .click();
  await about("Un fatto").getByLabel("Correggi la frase").fill("Per il modulo serve mezza giornata.");
  await about("Un fatto")
    .getByRole("button", { name: /^Giusto/ })
    .click();
  await expect(about("mezza giornata")).toContainText("confermato da Anna Neri");
  await about("nessuno legge")
    .getByRole("button", { name: /^Non serve/ })
    .click();
  await expect(about("nessuno legge")).toContainText("scartato da Anna Neri");
  await about("Sergio Donati")
    .getByRole("button", { name: /^Giusto/ })
    .click();
  await about("Chi decide quando")
    .getByRole("button", { name: /^Aggiungi alle cose da capire/ })
    .click();
  await expect(desk(page)).toContainText("Hai controllato tutto.");

  await page.goto(path + "&item=" + topic.id);
  await expect(desk(page)).toContainText("Per il modulo serve mezza giornata.");
  await expect(desk(page)).toContainText("Sergio Donati");
  await expect(desk(page)).not.toContainText("nessuno legge davvero");

  // Tornare indietro toglie la frase da ciò che si sa.
  await page.goto(path + "&view=sources&item=" + source.id);
  await about("Un fatto")
    .getByRole("button", { name: /^Annulla la conferma/ })
    .click();
  await expect(desk(page)).toContainText("Resta una cosa da controllare");
  const view = await call(page.request, "GET", "/api/v1/discovery/" + id);
  expect(view.topics.find((x: { id: string }) => x.id === topic.id).known).toBe("");
  await page.goto(path);
  const today = desk(page).getByTestId("discovery-today");
  await expect(today).toContainText("Controlla che cosa è uscito da «Call con i Sinistri»");

  // Chi legge vede le proposte ma non può deciderle.
  const reader = await openAs(browser, "pmo", slug, path + "&view=sources&item=" + source.id);
  await expect(desk(reader).getByTestId("discovery-finding")).toHaveCount(4);
  for (const name of [/^Giusto/, /^Non serve/, /^Annulla la conferma/, "Rileggi"])
    await expect(button(reader, name)).toHaveCount(0);
  await reader.context().close();
});

test("Discovery · riordino, domande per l’incontro, lettura automatica e tetto di spesa @readability", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { path, slug, send } = await newNotebook(page);
  await turnOnAi(page, slug);
  const known = "Chi propone si blocca sul modulo.\nIl Portafoglio completa tutto.";
  const topic = await send("topic", { rev: 1, notebook: { topic: { title: "Chi scrive la richiesta", known } } });
  await page.goto(path + "&item=" + topic.id);
  await button(page, /Rimetti in ordine/).click();
  await button(page, "Va bene, procedi").click();
  const tidy = desk(page).getByTestId("discovery-tidy");
  await expect(tidy.getByLabel(/^Proposta/)).not.toHaveValue("");
  await shot(page, "21-riordino");
  await tidy
    .getByRole("button", { name: /^Aggiungi alle cose da capire/ })
    .first()
    .click();
  await expect(tidy).toContainText("Aggiunto");
  await tidy.getByLabel(/^Proposta/).fill("Chi propone si blocca, e il Portafoglio completa.");
  await tidy.getByRole("button", { name: "Usa questo testo" }).click();
  await expect(tidy.getByRole("button", { name: "Usa questo testo" })).toHaveCount(0);
  await expect(desk(page)).toContainText("Chi propone si blocca, e il Portafoglio completa.");

  const meeting = await send("source", {
    kind: "interview",
    title: "Sara Villa",
    text: "",
    consent: true,
    notebook: { material: { people: "Sara Villa", topic_id: topic.id } },
  });
  await page.goto(path + "&view=sources&item=" + meeting.id);
  await button(page, /Proponi domande/).click();
  const proposed = desk(page).getByTestId("discovery-proposed");
  await proposed.getByRole("button", { name: /^Aggiungi: Quante volte/ }).click();
  await expect(desk(page).getByRole("checkbox", { name: /Quante volte/ })).toBeVisible();
  await shot(page, "22-incontro");

  await button(page, "Incontri e materiale").click();
  const settings = desk(page).getByTestId("discovery-ai");
  await settings.getByText("L’AI in questa Discovery").click();
  await expect(settings).toContainText("su 50,00");
  await settings.getByLabel(/^Leggi in automatico/).check();
  await expect(settings.getByLabel(/^Leggi in automatico/)).toBeChecked();
  await shot(page, "23-materiale");
  const text = "Il modulo ha ventisei voci obbligatorie, e chi propone ne capisce la metà.";
  const note = await send("source", { kind: "document", title: "Modulo", text, consent: true });
  await page.goto(path + "&view=sources&item=" + note.id);
  // Un file si legge al primo giro del lavoro periodico, ogni mezzo minuto.
  await expect(desk(page).getByTestId("discovery-finding")).toHaveCount(1, { timeout: 50000 });
  await button(page, "Incontri e materiale").click();
  await settings.getByText("L’AI in questa Discovery").click();
  await settings.getByLabel(/^Spesa massima/).fill("0");
  await settings.getByRole("button", { name: "Salva" }).click();
  await expect(settings).toContainText(/su 0,00/);
  await page.goto(path + "&item=" + topic.id);
  await button(page, /Rimetti in ordine/).click();
  await expect(desk(page)).toContainText("ha raggiunto la spesa massima del mese");

  // Chi collabora non cambia le scelte sull'AI.
  await login(page, "lead", slug);
  await page.goto(path + "&view=sources");
  await expect(settings).toContainText("letto in automatico: l’ha deciso Anna Neri");
  await expect(settings.getByRole("checkbox")).toHaveCount(0);
});

test("Discovery · la chat risponde con le fonti, resta salvata e diventa lavoro @readability", async ({
  page,
  browser,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { path, slug, send } = await newNotebook(page);
  await turnOnAi(page, slug);
  const topic = await send("topic", { rev: 1, notebook: { topic: { title: "Tempi" } } });
  await send("source", {
    kind: "note",
    title: "Modulo",
    text: "Il modulo ha ventisei voci obbligatorie e nessuno le capisce.",
    consent: true,
  });
  await send("source", { kind: "note", title: "Mio", text: "Il plafond lo decide solo Finanza.", private: true });
  await page.goto(path);
  await desk(page).getByTestId("discovery-guide").click();
  const chat = page.getByTestId("discovery-chat");
  await expect(chat).toContainText("Rispondo usando solo il vostro materiale");
  await chat.getByRole("button", { name: "Che cosa stiamo dimenticando?" }).click();
  const question = chat.getByLabel("La tua domanda");
  await expect(question).toHaveValue("Che cosa stiamo dimenticando?");
  await question.fill("Quante voci obbligatorie ci sono?");
  const ask = chat.getByRole("button", { name: "Chiedi", exact: true });
  await expect(ask).toBeDisabled();
  await shot(page, "24-chat-inizio");
  await chat.getByLabel(/possono andare al servizio AI/).check();
  await ask.click();
  await expect(chat).toContainText("ventisei voci obbligatorie");
  await expect(chat.getByRole("button", { name: /^\[\d+\] Modulo/ })).toBeVisible();
  await shot(page, "25-chat");
  await shot(page, "25-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  // Le note personali restano fuori, se non le si aggiunge.
  await question.fill("Chi decide il plafond?");
  await ask.click();
  await expect(chat).toContainText("Nel materiale non c’è");
  await chat.getByText("Usa questa risposta").first().click();
  await chat.getByLabel("A che cosa si riferisce").first().click();
  await page.getByRole("option", { name: "Tempi" }).click();
  await chat.getByRole("button", { name: "Aggiungi a quello che si sa" }).click();
  await expect(chat).toContainText("Aggiunto a «Tempi»");

  // Cambiando pagina e ricaricando, la conversazione si ritrova.
  await page.goto(path + "&item=" + topic.id);
  await expect(desk(page)).toContainText("ventisei voci obbligatorie");
  await desk(page).getByTestId("discovery-guide").click();
  await expect(chat).toContainText("Chi decide il plafond?");
  await chat.getByRole("button", { name: "Nuova conversazione" }).click();
  await chat.getByText("Una conversazione salvata").click();
  await chat.getByRole("button", { name: /^Quante voci/ }).click();
  await chat.getByRole("button", { name: "Elimina la conversazione" }).click();
  await chat.getByRole("button", { name: "Elimina la conversazione" }).click();
  await expect(chat.getByText(/conversazion[ei] salvat/)).toHaveCount(0);

  // Chi legge può chiedere, ma non trova le conversazioni altrui né i comandi per scrivere.
  const reader = await openAs(browser, "pmo", slug, path);
  await desk(reader).getByTestId("discovery-guide").click();
  const own = reader.getByTestId("discovery-chat");
  await own.getByLabel("La tua domanda").fill("Quante voci obbligatorie ci sono?");
  await own.getByLabel(/possono andare al servizio AI/).check();
  await own.getByRole("button", { name: "Chiedi", exact: true }).click();
  await expect(own).toContainText("ventisei voci obbligatorie");
  await expect(own.getByText("Usa questa risposta")).toHaveCount(0);
  await expect(own.getByRole("button", { name: /nel codice/ })).toHaveCount(0);
  await reader.context().close();
});

test("Discovery · la risposta trovata nel codice, dall’attesa alle prove @readability", async ({ page }) => {
  test.setTimeout(90000);
  page.setDefaultTimeout(15000);
  const { id, path, slug, send } = await newNotebook(page);
  await turnOnAi(page, slug);
  const topic = await send("topic", { rev: 1, notebook: { topic: { title: "Che cosa è urgente" } } });
  // GitHub non è raggiungibile da qui: la lettura vera è provata sul server, qui si guarda la pagina.
  const answer = await send("source", {
    kind: "note",
    title: "C’è già un’urgenza?",
    text: "Si può segnare una richiesta come urgente, ma la motivazione non è obbligatoria.",
    consent: true,
    notebook: { material: { topic_id: topic.id } },
  });
  const lookup = {
    id: answer.id,
    question: "C’è già un’urgenza?",
    topic_id: topic.id,
    repository: "",
    production: false,
    state: "running",
    looking: "internal/modules/demand",
    targets: [{ name: "esempio/ordini", commit: "abcdef1234567890" }],
    outcome: "",
    result: { answer: "", evidence: [], unsure: [] },
    source_id: "",
    cost: 0,
    name: "Anna Neri",
    asked: "2027-01-12T10:00:00Z",
    finished: null,
  };
  const done = {
    ...lookup,
    state: "done",
    outcome: "partial",
    source_id: answer.id,
    result: {
      answer: "Si può segnare una richiesta come urgente, ma la motivazione non è obbligatoria.",
      evidence: [
        {
          repo: "esempio/ordini",
          file: "internal/modules/demand/urgency.go",
          line: 42,
          shows: "Il campo dell’urgenza",
          url: "https://github.com/esempio/ordini/blob/abcdef1234567890/internal/modules/demand/urgency.go#L42",
        },
      ],
      unsure: ["Se vale anche per le richieste già inviate."],
    },
  };
  let lookups: object[] = [];
  await page.route("**/api/v1/discovery/" + id, async (route) => {
    if (route.request().method() === "POST") {
      const body = route.request().postDataJSON();
      if (body.action !== "lookup") return route.continue();
      expect(body).toMatchObject({ consent: true, lookup: { repository: "", topic_id: topic.id } });
      lookups = [lookup];
      return route.fulfill({ json: { id: lookup.id } });
    }
    const response = await route.fetch();
    const view = await response.json();
    for (const s of view.sources) if (s.id === answer.id) s.kind = "code";
    return route.fulfill({
      response,
      json: { ...view, repositories: ["esempio/ordini", "esempio/web"], production: true, lookups },
    });
  });
  await page.goto(path + "&item=" + topic.id);
  await button(page, /Cerca nel codice/).click();
  const form = desk(page).getByTestId("discovery-lookup-form");
  await expect(form).toContainText("la vede tutto il gruppo");
  await expect(form.getByRole("button", { name: "Cerca", exact: false }).first()).toBeDisabled();
  await form.getByLabel("Che cosa vuoi sapere?").fill("C’è già un’urgenza?");
  await shot(page, "26-codice-domanda");
  await form.getByRole("button", { name: /Cerca$/ }).click();
  await expect(desk(page).getByTestId("discovery-lookup")).toContainText("Sto leggendo: internal/modules/demand");
  lookups = [{ ...lookup, state: "failed", error: "choose" }];
  await expect(desk(page).getByTestId("discovery-lookup")).toContainText("Non ho capito in quale repository");
  await expect(button(page, /^Riprova/)).toBeVisible();
  lookups = [done];
  await page.reload();
  await expect(desk(page)).toContainText("C’è in parte");
  await shot(page, "27-codice-argomento");
  await button(page, /C’è già un’urgenza/).click();
  const found = desk(page).getByTestId("discovery-lookup-answer");
  await expect(found.getByRole("link", { name: "internal/modules/demand/urgency.go:42" })).toHaveAttribute(
    "href",
    /#L42$/,
  );
  await expect(found).toContainText("Se vale anche per le richieste già inviate.");
  await shot(page, "28-codice-risposta");
  await shot(page, "28-telefono", 375);
  expect(await axeSevere(page)).toEqual([]);
  await found.getByRole("button", { name: "Aggiungi a quello che si sa" }).click();
  await expect(found).toContainText("Aggiunto a «Che cosa è urgente»");
});
