// «Chi approva» (configurazione delegata): la vista unica degli iter di
// approvazione. Chi gestisce il budget lo modifica con l'anteprima in frasi e lo storico; il
// processo ha la scheda «Chi approva» (con il link dall'editor); chi non ha il permesso d'area la
// vede in sola lettura; sul telefono la tabella va a capo senza scorrimento orizzontale.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, openRuleWhoApproves } from "../fixtures";

/**
 * Quattro occhi (docs/four-eyes.md): chi gestisce la finanza non pubblica da solo una politica, la propone;
 * qui l'amministratore (un secondo responsabile) approva tutte le proposte in attesa dell'iter «Budget».
 */
async function approveProposals(playwright: Parameters<typeof apiAs>[0], baseURL: string) {
  const adm = await apiAs(playwright, baseURL, "admin");
  const { items } = await call<{ items: { id: string; sensitive_kind: string }[] }>(
    adm.req,
    "GET",
    "/api/v1/config-proposals?todo=1",
  );
  for (const p of items.filter((x) => x.sensitive_kind === "approval_policy"))
    await call(adm.req, "POST", `/api/v1/config-proposals/${p.id}/approve`);
}

test("budget: chi gestisce la finanza aggiunge una soglia, vede cosa cambia e lo storico", async ({
  page,
  playwright,
  baseURL,
}) => {
  await login(page, "finanza");
  await page.goto("/finance?tab=structure");
  const budget = page.getByRole("region", { name: "Budget", exact: true });
  await expect(budget.getByTestId("chi-approva-gestisce")).toContainText("Lo gestisce: Finanza");
  const soglie = budget.getByTestId("chi-approva-soglia");
  await expect(soglie.first()).toContainText("Fino a");
  await expect(soglie.last()).toContainText("Oltre");
  // Nomi leggibili, mai chiavi.
  await expect(budget).toContainText("Comitato investimenti");
  await expect(budget).not.toContainText("investment_committee");
  const prima = await soglie.count();
  // Si legge come tabella; «Modifica» apre i selettori.
  await expect(budget.getByRole("button", { name: "Aggiungi una soglia" })).toHaveCount(0);

  await budget.getByRole("button", { name: "Modifica" }).click();
  await budget.getByRole("button", { name: "Aggiungi una soglia" }).click();
  await expect(soglie).toHaveCount(prima + 1);
  const cambia = budget.getByTestId("chi-approva-cambia");
  await expect(cambia).toContainText("Cosa cambia se pubblichi");
  await expect(cambia.getByRole("listitem").first()).toContainText(/Nuova soglia «Fino a/);
  // La sintassi testuale sta solo in «Opzioni avanzate», chiuso.
  const advanced = budget.getByTestId("chi-approva-avanzate");
  await expect(advanced).not.toHaveAttribute("open", "");
  await cambia.getByRole("button", { name: "Pubblica" }).click();
  // Quattro occhi: la modifica è una proposta, l'iter resta com'è finché un secondo responsabile non approva.
  await expect(page.getByTestId("proposta-in-attesa").first()).toContainText("in attesa di approvazione");
  await approveProposals(playwright, baseURL!);
  await page.goto("/finance?tab=structure");
  // La soglia nuova ha le stesse firme di quella accanto: in lettura le due righe sono una sola, e la pagina lo dice.
  await expect(budget.getByTestId("chi-approva-stesse-firme")).toBeVisible();
  await expect(soglie).toHaveCount(prima);

  // Lo storico: la versione in vigore e quella di prima, con chi l'ha sostituita (chi ha approvato).
  await budget.getByTestId("chi-approva-dettagli").locator("summary").first().click();
  const storico = budget.getByTestId("chi-approva-storico");
  await storico.locator("summary").click();
  await expect(storico).toContainText("in vigore");
  await expect(storico).toContainText("sostituita da Admin Demo");
  // ogni versione dice cosa conteneva (per ogni caso, chi firma e in che ordine).
  await expect(storico.getByTestId("chi-approva-storico-passi").first()).toBeVisible();

  // Si torna come prima: la soglia aggiunta si toglie e si pubblica.
  await budget.getByRole("button", { name: "Modifica" }).click();
  await expect(soglie).toHaveCount(prima + 1);
  await soglie
    .nth(prima - 1)
    .getByRole("button", { name: /^Togli «/ })
    .click();
  await expect(soglie).toHaveCount(prima);
  await expect(cambia.getByRole("listitem").first()).toContainText("Non c'è più la soglia");
  await cambia.getByRole("button", { name: "Pubblica" }).click();
  await expect(page.getByTestId("proposta-in-attesa").first()).toContainText("in attesa di approvazione");
  await approveProposals(playwright, baseURL!);
  await page.goto("/finance?tab=structure");
  await expect(soglie).toHaveCount(prima);
});

test("processo: scheda «Chi approva» dall'editor, passi per nome, anteprima e scarta", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/processes/demand_standard");
  await page.getByRole("tab", { name: "Chi approva" }).click();
  const politica = page.getByTestId("chi-approva-politica").filter({ hasText: "Fase «Approvazione»" });
  await openRuleWhoApproves(politica);
  await expect(politica).toBeVisible();
  await politica.getByTestId("chi-approva-dettagli").locator("summary").first().click();
  await expect(politica.getByTestId("chi-approva-esiti")).toContainText("Se approvata passa in");
  const beyond = politica.getByTestId("chi-approva-soglia").last();
  await expect(beyond).toContainText("Oltre");
  await expect(beyond.getByRole("list")).toContainText(/Sponsor.*→.*PMO.*→.*Comitato investimenti/);
  // Un approvatore in più all'ultimo passo, poi si scarta.
  await politica.getByRole("button", { name: "Modifica" }).click();
  await beyond.getByRole("button", { name: "Aggiungi chi approva dopo" }).click();
  const choices = beyond.getByRole("combobox", { name: /^Chi approva al passo/ });
  await scegli(choices.last(), "Finanza");
  const cambia = politica.getByTestId("chi-approva-cambia");
  await expect(cambia.getByRole("listitem").first()).toContainText(
    /«Oltre .*»: prima Sponsor → PMO → Comitato investimenti, ora .*→ Finanza/,
  );
  await cambia.getByRole("button", { name: "Scarta le modifiche" }).click();
  await expect(cambia).toHaveCount(0);
  await expect(politica.getByRole("button", { name: "Modifica" })).toBeVisible();

  // Il link dell'editor (?view=who-approves&policy=<id>) apre questa scheda.
  await page.goto("/processes/demand_standard?view=who-approves");
  await expect(page.getByRole("tab", { name: "Chi approva" })).toHaveAttribute("aria-selected", "true");
  await expect(politica).toBeVisible();
});

test("processo: ogni passo dice se devono firmare tutti o ne basta uno, e un gruppo può essere l'approvatore", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/processes/demand_standard");
  await page.getByRole("tab", { name: "Chi approva" }).click();
  const politica = page.getByTestId("chi-approva-politica").filter({ hasText: "Fase «Approvazione»" });
  await openRuleWhoApproves(politica);
  const beyond = politica.getByTestId("chi-approva-soglia").last();
  // In lettura la frase dice già come si chiude il passo (i passi esistenti passano a «tutti»).
  await expect(beyond.getByTestId("chi-approva-modo-testo").first()).toContainText(
    "Devono firmare tutte le persone con questo ruolo",
  );
  await politica.getByRole("button", { name: "Modifica" }).click();
  // La scelta iniziale è «tutti»; «ne basta uno» cambia la frase e l'anteprima lo dice.
  const modo = beyond.getByTestId("chi-approva-modo").first();
  await expect(modo.getByRole("radio", { name: "Devono firmare tutti" })).toBeChecked();
  await modo.getByRole("radio", { name: "Ne basta uno" }).check();
  const cambia = politica.getByTestId("chi-approva-cambia");
  await expect(cambia).toContainText("Passo 1 (Sponsor): ora ne basta uno.");
  // i gruppi stanno nella tendina del passo, accanto a ruoli, organi e persone.
  const { groups } = await call<{ groups: { key: string; name: string }[] }>(
    page.request,
    "GET",
    "/api/v1/approval-policies/approvers",
  );
  expect(groups.length).toBeGreaterThan(0);
  const choices = beyond.getByRole("combobox", { name: /^Chi approva al passo/ });
  await scegli(choices.first(), { value: `group:${groups[0].key}` });
  await expect(beyond.getByTestId("chi-approva-modo").first()).toContainText("Chi deve firmare");
  await expect(cambia).toContainText(groups[0].name);
  await cambia.getByRole("button", { name: "Scarta le modifiche" }).click();
  await expect(cambia).toHaveCount(0);
});

test("processo: una regola può avere una condizione («Solo se…»), scritta con le frasi, e si scarta", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/processes/demand_standard");
  await page.getByRole("tab", { name: "Chi approva" }).click();
  const politica = page.getByTestId("chi-approva-politica").filter({ hasText: "Fase «Approvazione»" });
  await openRuleWhoApproves(politica);
  // In sola lettura nessun costruttore di condizioni.
  await expect(politica.getByTestId("chi-approva-condizione")).toHaveCount(0);
  await politica.getByRole("button", { name: "Modifica" }).click();
  await politica.getByRole("button", { name: "Aggiungi una condizione alla regola 1" }).click();
  const cond = politica.getByTestId("chi-approva-condizione");
  await expect(cond).toContainText("Solo se (regola 1)");
  await cond.getByRole("button", { name: "Aggiungi una riga" }).click();
  await expect(cond.getByRole("combobox", { name: "Dato" })).toBeVisible();
  // Condizione ancora da scrivere: non si pubblica, e lo dice.
  const cambia = politica.getByTestId("chi-approva-cambia");
  await expect(cambia).toContainText("Scrivi la condizione della regola, oppure toglila.");
  await expect(cambia.getByRole("button", { name: "Pubblica" })).toBeDisabled();
  await expectNoHorizontalScroll(page);
  // Si toglie la condizione e non resta niente da pubblicare.
  await cond.getByRole("button", { name: "Togli la condizione dalla regola 1" }).click();
  await expect(politica.getByTestId("chi-approva-condizione")).toHaveCount(0);
});

test("chi non gestisce l'area vede chi approva in sola lettura", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/risks?tab=settings");
  const politica = page.getByTestId("chi-approva-politica").first();
  await expect(politica).toBeVisible();
  await expect(politica.getByTestId("chi-approva-gestisce")).toContainText("Sola lettura");
  await expect(politica.getByRole("button", { name: "Aggiungi una soglia" })).toHaveCount(0);
  await expect(politica.getByRole("button", { name: "Pubblica" })).toHaveCount(0);
});

test("documenti controllati e deroghe ai gate: la stessa vista nelle loro pagine", async ({ page }) => {
  await login(page, "admin");
  const spaces = await call<{ items: { key: string }[] }>(page.request, "GET", "/api/v1/kb/spaces");
  await page.goto(`/documents/spaces/${spaces.items[0].key}/settings`);
  const doc = page.getByTestId("chi-approva-politica").filter({ hasText: "Documenti controllati" });
  await expect(doc.getByTestId("chi-approva-soglia")).toHaveCount(1);
  await doc.getByTestId("chi-approva-dettagli").locator("summary").first().click();
  await expect(doc.getByTestId("chi-approva-esiti")).toContainText("Se approvata passa in «Approvata»");
  await page.goto("/settings/gate");
  const gate = page.getByTestId("chi-approva-politica").filter({ hasText: "Override dei gate di rilascio" });
  await expect(gate).toBeVisible();
  // Nessuna soglia qui: «Sempre», senza «Aggiungi una soglia» anche in modifica.
  await expect(gate.getByTestId("chi-approva-soglia").first()).toContainText("Sempre");
  await gate.getByRole("button", { name: "Modifica" }).click();
  await expect(gate.getByRole("button", { name: "Aggiungi una soglia" })).toHaveCount(0);
});

test.describe("telefono", () => {
  test.use({ viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true });

  test("375 px: le soglie vanno a capo, nessuno scorrimento orizzontale", async ({ page }) => {
    await login(page, "finanza");
    await page.goto("/finance?tab=structure");
    const budget = page.getByRole("region", { name: "Budget", exact: true });
    await expect(budget.getByTestId("chi-approva-soglia").first()).toBeVisible();
    await expectNoHorizontalScroll(page);
    await budget.getByRole("button", { name: "Modifica" }).click();
    await expectNoHorizontalScroll(page);
    const aggiungi = budget.getByRole("button", { name: "Aggiungi una soglia" });
    const r = await aggiungi.boundingBox();
    expect(r?.height ?? 0, "bersaglio di almeno 44 px").toBeGreaterThanOrEqual(43);
  });

  test("375 px: la condizione di una regola sta nello schermo", async ({ page }) => {
    await login(page, "admin");
    await page.goto("/processes/demand_standard");
    await page.getByRole("tab", { name: "Chi approva" }).click();
    const politica = page.getByTestId("chi-approva-politica").filter({ hasText: "Fase «Approvazione»" });
    await openRuleWhoApproves(politica);
    await politica.getByRole("button", { name: "Modifica" }).click();
    const aggiungi = politica.getByRole("button", { name: "Aggiungi una condizione alla regola 1" });
    expect((await aggiungi.boundingBox())?.height ?? 0, "bersaglio di almeno 44 px").toBeGreaterThanOrEqual(43);
    await aggiungi.click();
    await politica.getByTestId("chi-approva-condizione").getByRole("button", { name: "Aggiungi una riga" }).click();
    await expect(politica.getByTestId("chi-approva-condizione").getByRole("combobox", { name: "Dato" })).toBeVisible();
    await expectNoHorizontalScroll(page);
  });
});
