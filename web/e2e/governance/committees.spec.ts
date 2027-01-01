// Comitati: la seduta si sposta e si annulla con la motivazione,
// una decisione si corregge prima del verbale e si rettifica dopo, le condizioni di un'approvazione sono
// voci con un responsabile che arrivano in «Da fare», «Chi approva» propone gli organi uno per uno e
// avvisa se un tipo di organo è ambiguo.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, showAllTodo, newRequest, scegli, uniq, openRuleWhoApproves } from "../fixtures";
import { budgetApprovato } from "../budget";

/** Un organo di prova con l'amministratore presidente e unico votante, e una richiesta da mettere all'ordine del giorno. */
async function seduta(playwright: Parameters<typeof apiAs>[0], baseURL: string, titolo: string) {
  const admin = await apiAs(playwright, baseURL, "admin");
  const me = await call(admin.req, "GET", "/api/v1/me");
  const meId = me.active_tenant.member_id as string;
  const body = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
    name: uniq("Tavolo comitati"),
    kind: "steering",
    chair_id: meId,
    members: [{ member_id: meId }],
  });
  const req = await apiAs(playwright, baseURL, "richiedente");
  const { key } = await newRequest(req.req, uniq("Richiesta in seduta"));
  await req.req.dispose();
  const meeting = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: titolo,
    scheduled_at: new Date(Date.now() + 7 * 86_400_000).toISOString(),
    location: "Sala A",
    propose: false,
  });
  await call(admin.req, "POST", `/api/v1/governance/meetings/${meeting.id}/items`, { element: key });
  return { admin: admin.req, meetingId: meeting.id, key, meId };
}

test("seduta: si sposta tenendo l'ordine del giorno, si inizia con conferma e si annulla con il perché", async ({
  page,
  playwright,
  baseURL,
}) => {
  const titolo = uniq("Seduta da spostare");
  const s = await seduta(playwright, baseURL!, titolo);
  await login(page, "admin");
  await page.goto(`/governance/meetings/${s.meetingId}`);
  await expect(page.getByRole("heading", { name: titolo })).toBeVisible();
  // Modifica: data e luogo cambiano, l'ordine del giorno resta.
  await page.getByRole("button", { name: "Modifica", exact: true }).click();
  const form = page.getByRole("form", { name: "Data, ora e luogo della seduta" });
  await form.getByLabel("Luogo").fill("Sala del consiglio");
  await form.getByRole("button", { name: "Salva le modifiche" }).click();
  await expect(form).toHaveCount(0);
  await expect(page.getByText("Sala del consiglio", { exact: true })).toBeVisible();
  await expect(page.locator("ol").getByText(s.key, { exact: true })).toBeVisible();
  // Prima dell'inizio: i convocati e il quorum che servirà, senza assenti, contatore dei decisi né verbale.
  const invited = page.getByTestId("presenze-seduta");
  await expect(invited.getByRole("heading", { name: "Convocati" })).toBeVisible();
  await expect(invited).toContainText("Per decidere serve almeno 1 votante presente su 1.");
  await expect(invited.getByRole("checkbox").first()).toBeEnabled();
  await expect(invited).not.toContainText("assente");
  await expect(invited).not.toContainText("quorum non raggiunto");
  await expect(page.getByText(/\d+\/\d+ decisi/)).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Verbale", exact: true })).toHaveCount(0);
  // «Inizia la seduta» chiede conferma; «Non ora» la lascia com'è.
  await page.getByRole("button", { name: "Inizia la seduta" }).click();
  const conferma = page.getByRole("group", { name: "Inizia la seduta" });
  await expect(conferma).toContainText("non torna pianificata");
  await conferma.getByRole("button", { name: "Non ora" }).click();
  // «Annulla la seduta…»: senza motivazione il pulsante non parte.
  await page.getByRole("button", { name: "Annulla la seduta…" }).click();
  const annulla = page.getByRole("form", { name: "Annulla la seduta" });
  await expect(annulla.getByRole("button", { name: "Annulla la seduta" })).toBeDisabled();
  await annulla.getByLabel("Perché la annulli").fill("Il presidente è in trasferta");
  await annulla.getByRole("button", { name: "Annulla la seduta" }).click();
  await expect(page.getByText("Seduta annullata", { exact: true })).toBeVisible();
  await expect(page.getByText(/Annullata (il |l').* da Admin Demo: «Il presidente è in trasferta»/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Modifica", exact: true })).toHaveCount(0);
  await s.admin.dispose();
});

test("decisione: si corregge prima del verbale, si rettifica dopo, con la motivazione", async ({
  page,
  playwright,
  baseURL,
}) => {
  const titolo = uniq("Seduta da correggere");
  const s = await seduta(playwright, baseURL!, titolo);
  await call(s.admin, "POST", `/api/v1/governance/meetings/${s.meetingId}/status`, { status: "held" });
  await call(s.admin, "PUT", `/api/v1/governance/meetings/${s.meetingId}/attendance`, {
    attendance: [{ member_id: s.meId, present: true }],
  });
  await call(s.admin, "POST", `/api/v1/governance/meetings/${s.meetingId}/items/${s.key}/decision`, {
    decision: "informational",
    note: "Presa d'atto.",
  });
  await login(page, "admin");
  await page.goto(`/governance/meetings/${s.meetingId}`);
  // A seduta iniziata tornano presenze e verbale.
  await expect(page.getByTestId("presenze-seduta")).toContainText("quorum raggiunto");
  await expect(page.getByRole("heading", { name: "Verbale", exact: true })).toBeVisible();
  const punto = page.getByRole("listitem").filter({ has: page.getByText(s.key, { exact: true }) });
  // Correzione a seduta svolta: approvata con condizioni, una voce con la scadenza.
  await punto.getByRole("button", { name: "Correggi la decisione…" }).click();
  const corr = punto.getByRole("form", { name: "Correggi la decisione…" });
  await expect(corr).toContainText("Decisione registrata: presa d'atto.");
  await scegli(corr.getByRole("combobox", { name: "Decisione giusta" }), "approvata con condizioni");
  await corr.getByLabel("Condizione 1").fill("Piano dei costi entro marzo");
  await corr.getByLabel("Perché la correggi").fill("Il comitato aveva approvato con condizioni");
  await corr.getByRole("button", { name: "Correggi la decisione" }).click();
  await expect(corr).toHaveCount(0);
  await expect(punto.getByText("approvata con condizioni").first()).toBeVisible();
  await expect(
    punto.getByText(
      /Corretta da Admin Demo (il |l').*: era «presa d'atto», ora «approvata con condizioni»\. Perché: Il comitato aveva approvato con condizioni/,
    ),
  ).toBeVisible();
  // Verbale approvato: il punto non cambia, la rettifica è un atto nuovo del presidente.
  await call(s.admin, "POST", `/api/v1/governance/meetings/${s.meetingId}/minutes/approve`);
  await page.reload();
  await punto.getByRole("button", { name: "Rettifica la decisione…" }).click();
  const rett = punto.getByRole("form", { name: "Rettifica la decisione…" });
  await expect(rett).toContainText("Il verbale è approvato e non cambia");
  await scegli(rett.getByRole("combobox", { name: "Decisione giusta" }), "rinviata");
  await rett.getByLabel("Motivazione").fill("Serve un'analisi dei rischi");
  await rett.getByLabel("Perché la correggi").fill("Il verbale riporta un esito diverso da quello votato");
  await rett.getByRole("button", { name: "Registra la rettifica" }).click();
  await expect(rett).toHaveCount(0);
  await expect(punto.getByText("rinviata · rettificata")).toBeVisible();
  await expect(
    punto.getByText(
      /Rettificata dopo il verbale da Admin Demo (il |l').*: ora «rinviata», nel verbale «approvata con condizioni»/,
    ),
  ).toBeVisible();
  await s.admin.dispose();
});

test("condizioni: lo sponsor approva con condizioni, chi ha chiesto le trova in «Da fare» e le segna come soddisfatte", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Badge con condizioni");
  const { id, key } = await newRequest(req, title);
  await req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  await budgetApprovato(playwright, baseURL!, key);
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await advance(dm.req, id, "Approvazione");
  await dm.req.dispose();

  // Lo sponsor approva con due condizioni, una per una (anche fuori dalla seduta): senza responsabile
  // vanno a chi ha chiesto l'approvazione.
  await login(page, "sponsor");
  await page.goto(`/e/${key}`);
  page.locator('[data-gruppo="seguito"]').click();
  await page.getByRole("tab", { name: /Approvazioni/ }).click();
  await page.getByRole("button", { name: "Con condizioni", exact: true }).click();
  const cond = page.getByTestId("condizioni-input");
  await cond.getByRole("textbox", { name: "Condizione 1" }).fill("Contratto di manutenzione firmato");
  await cond.getByRole("button", { name: "Aggiungi una condizione" }).click();
  await cond.getByRole("textbox", { name: "Condizione 2" }).fill("Test di sicurezza superati");
  await page.getByRole("button", { name: /^Conferma:/ }).click();
  const elenco = page.getByTestId("condizioni-richiesta");
  await expect(elenco).toContainText("0 di 2 soddisfatte");
  await expect(elenco.getByTestId("condizione").first()).toContainText("a carico di Sara Villa");

  // Chi ha chiesto l'approvazione le trova in «Da fare».
  await page.context().clearCookies();
  await login(page, "dm");
  await page.goto("/todo");
  await showAllTodo(page);
  const sezione = page.getByRole("region", { name: /^Condizioni da soddisfare/ });
  const voce = sezione
    .getByRole("listitem")
    .filter({ hasText: "Contratto di manutenzione firmato" })
    .filter({ hasText: key });
  await expect(voce).toBeVisible();
  await voce.getByRole("link", { name: "Apri la richiesta" }).click();
  page.locator('[data-gruppo="seguito"]').click();
  await page.getByRole("tab", { name: /Approvazioni/ }).click();
  const prima = page.getByTestId("condizione").filter({ hasText: "Contratto di manutenzione firmato" });
  await prima.getByRole("button", { name: "Segna come soddisfatta" }).click();
  await prima.getByLabel("Come è stata soddisfatta (facoltativo)").fill("Firmato il 3 marzo");
  await prima.getByRole("button", { name: "Segna come soddisfatta" }).click();
  await expect(page.getByTestId("condizioni-richiesta")).toContainText("1 di 2 soddisfatte");
  await expect(prima).toContainText("soddisfatta da Sara Villa");
  await page.goto("/todo");
  await showAllTodo(page);
  await expect(
    page.getByRole("listitem").filter({ hasText: "Contratto di manutenzione firmato" }).filter({ hasText: key }),
  ).toHaveCount(0);
});

test("chi approva: gli organi si scelgono uno per uno e un tipo ambiguo è segnalato", async ({ page }) => {
  await login(page, "admin");
  // L'ambiguità (due organi dello stesso tipo) si simula sulla risposta, per non cambiare gli organi della demo.
  await page.route(/\/api\/v1\/approval-policies\/[0-9a-f-]{36}$/, async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    if (JSON.stringify(body.rules).includes('"body":"investment_committee"')) {
      body.ambiguous = {
        "body:investment_committee": [
          { key: "a", name: "Comitato investimenti" },
          { key: "b", name: "Comitato investimenti digitali" },
        ],
      };
    }
    await route.fulfill({ response: res, json: body });
  });
  await page.goto("/processes/demand_standard?view=who-approves");
  const politica = page.getByTestId("chi-approva-politica").filter({ hasText: "Fase «Approvazione»" });
  await openRuleWhoApproves(politica);
  await expect(politica.getByTestId("chi-approva-ambiguo")).toContainText(
    "Comitato investimenti o Comitato investimenti digitali",
  );
  await expect(politica.getByText("più organi: scegli quale").first()).toBeVisible();
  // In modifica il selettore propone gli organi della demo, ognuno con il suo nome.
  await politica.getByRole("button", { name: "Modifica" }).click();
  const beyond = politica.getByTestId("chi-approva-soglia").last();
  await expect(beyond.getByText(/Ci sono più organi di questo tipo/).first()).toBeVisible();
  await beyond.getByRole("button", { name: "Aggiungi chi approva dopo" }).click();
  const scelta = beyond.getByRole("combobox", { name: /^Chi approva al passo/ }).last();
  await scelta.click();
  await expect(page.getByRole("option", { name: "Comitato investimenti", exact: true })).toBeVisible();
  await page.keyboard.press("Escape");
  await politica.getByTestId("chi-approva-cambia").getByRole("button", { name: "Scarta le modifiche" }).click();
  await expect(politica.getByRole("button", { name: "Modifica" })).toBeVisible();
  // Le richieste ancora in volo alla chiusura della pagina non vanno intercettate.
  await page.unrouteAll({ behavior: "ignoreErrors" });
});
