import { expect, test, type Page } from "@playwright/test";
import { readFile } from "node:fs/promises";
import { decideDiscovery } from "../discoveryProcess";
import { call, expectNoHorizontalScroll, login } from "../fixtures";
import { misuraLeggibilita } from "../readability";
import { axeSevere } from "../sdlc-regulated-helpers";
import { newNotebook, openAs } from "./notebookHelpers";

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

test("Discovery · il documento: testo con le fonti, scelte, che cosa serve, Word @readability", async ({
  page,
  browser,
}) => {
  test.setTimeout(90000);
  page.setDefaultTimeout(10000);
  const { path, slug, send } = await newNotebook(page);
  await page.goto(path + "&view=document");
  await expect(desk(page)).toContainText("Il documento nasce dalle cose che volete capire");
  const topic = await send("topic", { rev: 1, notebook: { topic: { title: "Chi scrive la richiesta" } } });
  await send("topic", { rev: 1, notebook: { topic: { title: "Budget e plafond" } } });
  await send("topic", { rev: 1, notebook: { topic: { title: "Che cosa è urgente" } } });
  await send("lead", {
    rev: 1,
    notebook: { lead: { topic_id: topic.id, kind: "idea", title: "Bastano sei domande" } },
  });
  await send("source", {
    kind: "interview",
    title: "Marta Rinaldi",
    text: "Mi blocco sul modulo.",
    consent: true,
    notebook: { material: { people: "Marta Rinaldi", area: "Sinistri", held_at: "2026-11-18T10:00:00Z" } },
  });
  await page.reload();
  const part = desk(page).getByTestId("discovery-part").first();
  await expect(part).toContainText("Bastano sei domande Ipotesi, da confermare");
  await button(page, "Scrivi quello che sapete: Chi scrive la richiesta").click();
  await part.getByLabel("Quello che sappiamo").fill("Chi propone si blocca sul modulo.\nServono due o tre giri.");
  await part.getByText(/^Da dove viene/).click();
  await part.getByLabel(/Incontro con Marta Rinaldi/).check();
  await part.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(part).toContainText("Chi propone si blocca sul modulo.");
  // Il documento dice da quale area viene, mai il nome di chi ha parlato.
  await expect(part.getByRole("button", { name: "Sinistri, 18 novembre" })).toBeVisible();
  await expect(part).not.toContainText("Marta");

  await part.getByRole("button", { name: "Segna una scelta da fare" }).click();
  await part.getByLabel("Che cosa bisogna decidere?").fill("Chi completa la richiesta?");
  await part.getByLabel("Idea 1", { exact: true }).fill("Chi la propone, con un aiuto");
  await expect(part.getByRole("button", { name: "Salva", exact: true })).toBeDisabled();
  await part.getByLabel("Idea 2", { exact: true }).fill("Il Portafoglio");
  await part.getByLabel("Chi la chiede (facoltativo)").last().fill("Portafoglio IT");
  await part.getByRole("button", { name: "Salva", exact: true }).click();
  const choice = part.getByTestId("discovery-decision");
  await expect(choice).toContainText("Da decidere: Chi completa la richiesta?");

  for (const text of ["Una guida a domande", "Vedere a che punto è la richiesta"]) {
    await part.getByRole("button", { name: "Aggiungi una cosa che serve" }).click();
    await part.getByLabel("Che cosa serve", { exact: true }).fill(text);
    await part.getByRole("button", { name: "Salva", exact: true }).click();
    await expect(part.getByTestId("discovery-need").filter({ hasText: text })).toBeVisible();
  }
  await expect(part.getByTestId("discovery-need").last()).toContainText("2");
  await shot(page, "10-documento");
  await shot(page, "10-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  expect(await axeSevere(page)).toEqual([]);

  // «Il quadro» porta alla scelta da fare, dentro il documento.
  await button(page, "Il quadro").click();
  await desk(page)
    .getByTestId("discovery-today")
    .getByRole("button", { name: /Da decidere/ })
    .click();
  await expect(button(page, "Documento")).toHaveAttribute("aria-pressed", "true");
  await choice.getByRole("button", { name: "Scegliamo questa: Il Portafoglio" }).click();
  await expect(choice).toContainText("Deciso: Il Portafoglio");
  await expect(choice).toContainText("Anna Neri");
  await choice.getByRole("button", { name: "Riapri" }).click();
  await expect(choice).toContainText("Da decidere");
  await choice.getByRole("button", { name: /^Scegliamo questa: Chi la propone/ }).click();
  await expect(choice).toContainText("Deciso: Chi la propone, con un aiuto");

  const download = page.waitForEvent("download");
  await button(page, "Scarica in Word").click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(/\.docx$/);
  expect((await readFile(await file.path())).subarray(0, 2).toString()).toBe("PK");

  const reader = await openAs(browser, "pmo", slug, path + "&view=document");
  await expect(desk(reader)).toContainText("Deciso: Chi la propone, con un aiuto");
  for (const name of [/^Modifica/, "Riapri", "Elimina", "Crea una richiesta da qui", "Segna una scelta da fare"])
    await expect(button(reader, name)).toHaveCount(0);
  await expect(button(reader, "Scarica in Word")).toBeVisible();
  await reader.context().close();
});

test("Discovery · dalle cose che servono a due richieste in Demand e al progetto @readability", async ({ page }) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(10000);
  const api = page.request;
  const { id, slug, send } = await newNotebook(page);
  const me = (await login(page, "admin", slug)).active_tenant!;
  // Chi modifica prepara la bozza; per mandarla in Demand serve il permesso di pubblicare.
  await login(page, "lead", slug);
  const needs: Record<string, string> = {};
  for (const [title, known, need] of [
    ["Vulnerabilità", "Le segnalazioni arrivano due volte.", "Riconciliare le segnalazioni per ambiente"],
    ["Richieste", "Chi propone si blocca sul modulo.", "Una guida a domande"],
  ]) {
    const topic = await send("topic", { rev: 1, notebook: { topic: { title, known } } });
    needs[need] = (await send("need", { rev: 1, notebook: { need: { topic_id: topic.id, text: need } } })).id;
  }
  const document = "/discovery?view=document&id=" + id;
  await page.goto(document);
  const draft = async (need: string) => {
    await button(page, "Crea una richiesta da qui").click();
    await expect(button(page, "Crea la bozza")).toBeDisabled();
    await desk(page)
      .getByLabel("Metti nella richiesta: " + need)
      .check();
    if (need === "Una guida a domande") await shot(page, "11-scelta");
    await button(page, "Crea la bozza").click();
    await expect(desk(page).getByRole("heading", { name: need, exact: true })).toBeVisible();
  };
  await draft("Una guida a domande");
  await expect(desk(page)).toContainText("Chi propone si blocca sul modulo.");
  await expect(desk(page)).not.toContainText("Le segnalazioni arrivano due volte.");
  await expect(desk(page)).toContainText("serve il permesso di pubblicare");
  await expect(button(page, "Manda in Demand")).toHaveCount(0);

  const owner = { titled: "Riconciliare le segnalazioni per ambiente", other: "Una guida a domande" };
  await login(page, "dm", slug);
  await page.goto(document);
  await expect(desk(page).getByTestId("discovery-requests")).toContainText("Bozza, solo in questa Discovery");
  await draft(owner.titled);
  await button(page, "Modifica").click();
  await desk(page).getByText("Altro: criteri, applicazioni, stima, attività").click();
  await button(page, /Aggiungi work package/).click();
  await desk(page).getByLabel("Work package 1", { exact: true }).fill("Verifica con gli utenti");
  await desk(page).getByLabel("Inizio", { exact: true }).fill("2027-01-11");
  await desk(page).getByLabel("Fine", { exact: true }).fill("2027-01-15");
  await button(page, "Salva").click();
  await expect(desk(page)).toContainText("Verifica con gli utenti");
  await expect(desk(page).getByText("Versioni precedenti")).toBeVisible();
  const publish = async () => {
    await button(page, "Manda in Demand").click();
    await expect(button(page, "Manda la bozza")).toBeDisabled();
    await desk(page)
      .getByLabel(/^Ho riletto il testo/)
      .check();
    await shot(page, "12-invio");
    await button(page, "Manda la bozza").click();
    await expect(desk(page).locator('.ds-status a[href^="/requests/"]')).toBeVisible();
  };
  await publish();
  await button(page, /Torna al documento/).click();
  await desk(page)
    .getByTestId("discovery-requests")
    .getByRole("button", { name: new RegExp(owner.other) })
    .click();
  await publish();

  await login(page, "admin", slug);
  const { records, links } = await call(api, "GET", "/api/v1/discovery/" + id);
  const key = (title: string) => {
    const record = records.find((r: { content: { title: string } }) => r.content.title === title);
    return links.find((l: { id: string }) => l.id === record.id).demand;
  };
  await decideDiscovery(api, me.member_id, key(owner.titled), key(owner.other));
  await page.goto(document);
  const requests = desk(page).getByTestId("discovery-requests");
  await expect(requests).toContainText(key(owner.titled));
  await shot(page, "13-richieste");
  await requests.getByRole("button", { name: new RegExp(owner.other) }).click();
  await expect(desk(page)).toContainText("Sospeso");
  await button(page, /Torna al documento/).click();
  await requests.getByRole("button", { name: new RegExp(owner.titled) }).click();
  await button(page, "Consolida nel progetto").click();
  await desk(page).getByRole("combobox").first().click();
  await page.getByRole("option", { name: "Crea nuova voce" }).click();
  await desk(page)
    .getByLabel(/Confermo i materiali/)
    .check();
  await button(page, "Consolida nel progetto").last().click();
  // Chi amministra non partecipa a questa Discovery: per modificarla dice perché.
  const asked = page.getByTestId("ufficio-dialogo");
  await asked.getByLabel("Perché agisci d'ufficio").fill("Verifica dell'esito delle richieste");
  await asked.getByRole("button", { name: "Conferma d'ufficio" }).click();
  await expect(desk(page)).toContainText("Materiali trasferiti");
  await shot(page, "14-progetto");
  await shot(page, "14-telefono", 375);
});
