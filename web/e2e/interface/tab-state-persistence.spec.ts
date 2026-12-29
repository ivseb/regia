// Le modifiche non salvate restano cambiando scheda e uscendo
// si avvisa (useBozzaModulo), un doppio clic non crea doppioni (useInvioUnico), il foglio ore capisce
// «2 ore» e non cancella ciò che non capisce, la data della richiesta di correzione si legge, il
// questionario salva l'ultima risposta uscendo, i filtri dei registri restano con «indietro»,
// l'eliminazione torna all'elenco di provenienza.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, openSection, call, login, newRequest, scegli, uniq, chosenValue, wholeCompany } from "../fixtures";

/** Passa alla scheda «Attività» dell'elemento e torna a quella di prima. */
async function switchTabAndReturn(page: Page) {
  const altrove = page.locator('[data-gruppo="storia"], [data-gruppo="seguito"]');
  const prima = page.getByRole("tab", { selected: true }).first();
  const nome = (await prima.innerText()).trim();
  const groupBefore = page.locator("[data-gruppo][aria-current]");
  const gruppo = (await groupBefore.count()) > 0 ? await groupBefore.getAttribute("data-gruppo") : null;
  const attivita = page.getByRole("tab", { name: /^Attività/ }).first();
  // Progetto e richiesta raggruppano le schede: «Attività» sta in «Storia» o in «Storia e allegati».
  if (!(await attivita.isVisible())) await altrove.click();
  await attivita.click();
  await expect(attivita).toHaveAttribute("aria-selected", "true");
  if (gruppo && gruppo !== "storia" && gruppo !== "seguito") await page.locator(`[data-gruppo="${gruppo}"]`).click();
  await page.getByRole("tab").filter({ hasText: nome }).first().click();
}

// Ogni spec che invia settimane della stessa persona ha la sua fascia di 300 settimane (questa: 930-1229 fa),
// così due spec in parallelo non prendono la stessa settimana.
/** Lunedì di una settimana passata scelta a caso (i test girano in parallelo sullo stesso server). */
function pastWeek() {
  const d = new Date();
  d.setDate(d.getDate() - ((d.getDay() + 6) % 7) - 7 * (930 + Math.floor(Math.random() * 300)));
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

test("dati della richiesta: il testo resta cambiando scheda, uscendo dalla pagina si avvisa", async ({
  page,
  playwright,
  baseURL,
}) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const { key } = await newRequest(dm.req, uniq("Portale fornitori"));
  await dm.req.dispose();
  await login(page, "dm");
  await page.goto(`/e/${key}?tab=details`);
  await page.locator('[data-rimedio="estimate"]').getByRole("button", { name: "Modifica", exact: true }).click();
  const form = page.getByRole("form", { name: "Modifica i dati" });
  await form.getByLabel("Stima minima (€)").fill("12.000");
  await form.getByLabel("Stima massima (€)").fill("18.000");

  await switchTabAndReturn(page);
  await expect(form).toBeVisible();
  await expect(form.getByLabel("Stima minima (€)")).toHaveValue("12.000");
  await expect(form.getByLabel("Stima massima (€)")).toHaveValue("18.000");

  // Uscendo verso un'altra pagina: «hai modifiche non salvate»; annullando si resta.
  const nav = page.getByRole("navigation", { name: "Navigazione principale" });
  let domanda = "";
  page.once("dialog", (d) => {
    domanda = d.message();
    void d.dismiss();
  });
  await nav.getByRole("link", { name: "Richieste", exact: true }).click();
  await expect.poll(() => domanda).toContain("modifiche non salvate");
  await expect(page).toHaveURL(new RegExp(`/e/${key}`));
  await expect(form.getByLabel("Stima minima (€)")).toHaveValue("12.000");
  // Confermando si esce.
  page.once("dialog", (d) => void d.accept());
  await nav.getByRole("link", { name: "Richieste", exact: true }).click();
  await expect(page).toHaveURL(/\/requests/);
});

test("nuovo budget: le righe e il totale restano cambiando scheda", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "finanza");
  const admin = await apiAs(playwright, baseURL!, "admin");
  const year = 5000 + test.info().parallelIndex * 100 + Math.floor(Math.random() * 100);
  const fy = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: uniq("ES bozza"),
    start_date: `${year}-01-01`,
    end_date: `${year}-12-31`,
    envelope_cents: 50_000_000,
  });
  const { items } = await call<{ items: { id: string; status: string }[] }>(
    req,
    "GET",
    `/api/v1/budget/periods?fiscal_year_id=${fy.id}`,
  );
  if (items[0].status === "planning") await call(req, "POST", `/api/v1/budget/periods/${items[0].id}/open`);
  const r = await newRequest(admin.req, uniq("Richiesta con budget a metà"));
  await call(admin.req, "PATCH", `/api/v1/demand/requests/${r.id}`, { budget_period_id: items[0].id });

  await login(page, "finanza");
  await page.goto(`/finance?request=${r.key}`);
  const form = page.getByTestId("nuovo-budget");
  await expect(form).toBeVisible();
  await form
    .getByLabel(/^Importo/)
    .first()
    .fill("1500");
  await form.getByRole("button", { name: "Aggiungi una voce" }).click();
  await form
    .getByLabel(/^Importo/)
    .nth(1)
    .fill("500");

  const tabs = page.getByRole("navigation", { name: "Finanza" });
  await tabs.getByRole("link", { name: "Costi" }).click();
  await expect(tabs.getByRole("link", { name: "Costi" })).toHaveAttribute("aria-current", "page");
  await page.goBack();
  await expect(form).toBeVisible();
  await expect(form.getByLabel(/^Importo/)).toHaveCount(2);
  await expect(form.getByLabel(/^Importo/).first()).toHaveValue("1.500");
  await expect(form.getByLabel(/^Importo/).nth(1)).toHaveValue("500");
  await req.dispose();
  await admin.req.dispose();
});

test("WP a fornitore e Panoramica: contratto, SAL e scadenza restano cambiando scheda", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Commessa bozza"),
    template: "contract",
    no_phases: true,
  });
  const wp = await call<{ key: string }>(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Fornitura",
    delivery_mode: "supplier",
    estimate_effort_days: 5,
    start: "2031-05-05",
    end: "2031-05-30",
  });
  await login(page, "admin");
  await page.goto(`/e/${wp.key}?tab=details`);
  const contratto = page.getByTestId("fornitore-contratto");
  await contratto.getByLabel("Riferimento del contratto").fill("Ordine 77/B");
  const sal = page.getByTestId("sal-form");
  await sal.getByTestId("sal-percent").fill("40");
  await sal.getByLabel("Nota (facoltativa)").fill("Primo rilascio");
  await switchTabAndReturn(page);
  await expect(contratto.getByLabel("Riferimento del contratto")).toHaveValue("Ordine 77/B");
  await expect(sal.getByTestId("sal-percent")).toHaveValue("40");
  await expect(sal.getByLabel("Nota (facoltativa)")).toHaveValue("Primo rilascio");

  await page.goto(`/e/${p.key}?tab=overview`);
  await openSection(page, "Altri dettagli");
  const box = page.getByTestId("panoramica-scadenza");
  await box.getByLabel("Scadenza del progetto").fill("2033-01-15");
  await switchTabAndReturn(page);
  await expect(box.getByLabel("Scadenza del progetto")).toHaveValue("2033-01-15");
  await req.dispose();
});

test("BIA: la cella scelta resta cambiando scheda", async ({ page }) => {
  await login(page, "admin");
  const cap = await call(page.request, "POST", "/api/v1/architecture/capabilities", { name: uniq("Tesoreria") });
  const bia = await call(page.request, "POST", "/api/v1/continuity/bia", { capability: cap.id });
  await page.goto(`/e/${bia.key}`);
  const section = page.getByRole("region", { name: "Impatto nel tempo" });
  await scegli(section.getByLabel("Economico, dopo 4 ore"), /^4 · /);
  expect(await chosenValue(section.getByLabel("Economico, dopo 4 ore"))).toBe("4");
  await switchTabAndReturn(page);
  await expect(section).toBeVisible();
  await expect(section.getByLabel("Economico, dopo 4 ore")).toHaveAttribute("data-value", "4");
});

test("doppio clic su «Crea il progetto» e su «Crea» di una nuova applicazione: un elemento solo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await login(page, "admin");
  await page.goto("/projects/new");
  const title = uniq("Progetto doppio clic");
  await page.getByLabel("Titolo").fill(title);
  await wholeCompany(page);
  await page.getByRole("button", { name: "Crea il progetto" }).dblclick();
  await expect(page).toHaveURL(/\/e\/PRJ-\d+/);
  await page.waitForTimeout(1500);
  const projects = await call<{ items: { title: string }[] }>(req, "GET", "/api/v1/projects");
  expect(projects.items.filter((x) => x.title === title)).toHaveLength(1);

  await page.goto("/architecture?tab=applications");
  await page.getByRole("button", { name: /^Nuova applicazione/ }).click();
  const name = uniq("App doppio clic");
  await page.getByLabel("Nome", { exact: true }).fill(name);
  await wholeCompany(page);
  await page.getByRole("button", { name: "Crea", exact: true }).dblclick();
  const howMany = async () =>
    (await call<{ items: { name: string }[] }>(req, "GET", "/api/v1/architecture/applications")).items.filter(
      (a) => a.name === name,
    ).length;
  await expect.poll(howMany).toBeGreaterThan(0);
  await page.waitForTimeout(1500);
  expect(await howMany()).toBe(1);
  await req.dispose();
});

async function weekWithEntry(playwright: Parameters<typeof apiAs>[0], baseURL: string) {
  const admin = await apiAs(playwright, baseURL, "admin");
  const team = uniq("Team ore a parole");
  await call(admin.req, "POST", "/api/v1/teams", { name: team });
  const spaces = await call(admin.req, "GET", "/api/v1/work/spaces");
  const space = spaces.items.find((s: { team: string }) => s.team === team).key as string;
  const item = await call<{ id: string; key: string }>(admin.req, "POST", `/api/v1/work/spaces/${space}/items`, {
    type: "story",
    title: "Lavoro a ore",
  });
  return { admin, item };
}

test("foglio ore: «1 ora e mezza» si salva, un testo non valido resta con l'errore, uscendo si salva", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { admin, item } = await weekWithEntry(playwright, baseURL!);
  const dev = await apiAs(playwright, baseURL!, "dev");
  const week = pastWeek();
  await call(dev.req, "POST", `/api/v1/work/elements/${item.key}/time`, { duration: "1h", date: week });
  const giorni = async () => {
    const ts = await call<{ rows: { id: string; days: number[] }[] }>(
      dev.req,
      "GET",
      `/api/v1/work/timesheet?week=${week}`,
    );
    return ts.rows.find((r) => r.id === item.id)?.days ?? [];
  };

  await login(page, "dev");
  await page.goto(`/time?week=${week}`);
  const cella = (d: number) => page.locator(`[data-cell="${item.id}:${d}"]`);
  await cella(1).fill("1 ora e mezza");
  await cella(1).press("Tab");
  await expect.poll(async () => (await giorni())[1]).toBe(90);

  await cella(2).fill("tanto");
  await cella(2).press("Tab");
  await expect(cella(2)).toHaveValue("tanto");
  await expect(cella(2)).toHaveAttribute("aria-invalid", "true");
  await expect(page.getByRole("alert").filter({ hasText: "non è una durata" })).toBeVisible();

  // Uscendo dalla pagina senza lasciare la cella il valore si salva lo stesso.
  await cella(3).fill("2 ore");
  await page.evaluate(() => (document.querySelector('a[href^="/time/report"]') as HTMLAnchorElement).click());
  await expect(page).toHaveURL(/\/time\/report/);
  await expect.poll(async () => (await giorni())[3]).toBe(120);
  await admin.req.dispose();
  await dev.req.dispose();
});

test("correzione delle ore approvate: la data della richiesta si legge", async ({ page, playwright, baseURL }) => {
  const { admin, item } = await weekWithEntry(playwright, baseURL!);
  await call(admin.req, "PUT", "/api/v1/work/time/settings", { require_approval: true, approver_mode: "admin" });
  const dev = await apiAs(playwright, baseURL!, "dev");
  const member = dev.me.active_tenant!.member_id;
  const week = pastWeek();
  await call(dev.req, "POST", `/api/v1/work/elements/${item.key}/time`, { duration: "2h", date: week });
  await call(dev.req, "POST", "/api/v1/work/timesheet/submit", { week });
  await call(admin.req, "POST", "/api/v1/work/timesheet/decide", { member, week, approve: true });
  await call(dev.req, "POST", "/api/v1/work/timesheet/correction", { week, reason: uniq("Mancava mezz'ora") });

  await login(page, "dev");
  await page.goto(`/time?week=${week}`);
  await expect(page.getByText(/Hai chiesto una correzione (il |l')\d{1,2}\/\d{1,2}\/\d{4}/)).toBeVisible();
  await expect(page.getByText("Hai chiesto una correzione il —")).toHaveCount(0);
  await admin.req.dispose();
  await dev.req.dispose();
});

test("questionario: l'ultima risposta si salva anche cambiando pagina subito", async ({
  page,
  playwright,
  baseURL,
}) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const { id } = await newRequest(dm.req, uniq("Nuovo portale clienti"));
  const opened = await call(dm.req, "POST", `/api/v1/elements/${id}/reviews`, { type: "preliminary_dpia" });
  const rk = opened.review.key as string;

  await login(page, "dm");
  await page.goto(`/assessments/${rk}`);
  const testo = uniq("Gestione dei contratti dei clienti");
  await page.getByRole("textbox", { name: /Per quale finalità/ }).fill(testo);
  // Subito un'altra pagina, prima del salvataggio automatico e senza lasciare il campo (come con una
  // scorciatoia o «indietro»): il clic dallo script non sposta il fuoco.
  await page.evaluate(() => (document.querySelector('nav a[href="/requests"]') as HTMLAnchorElement).click());
  await expect(page).toHaveURL(/\/requests/);
  await expect
    .poll(async () => JSON.stringify((await call(dm.req, "GET", `/api/v1/reviews/${rk}`)).answers ?? {}))
    .toContain(testo);
  await dm.req.dispose();
});

test("registro dei rischi e degli incidenti: i filtri restano con «indietro»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rischi = await apiAs(playwright, baseURL!, "rischi");
  const title = uniq("Rischio filtrato");
  const risk = await call<{ key: string }>(rischi.req, "POST", "/api/v1/risks", {
    title,
    category: "Sicurezza",
    inherent_likelihood: 2,
    inherent_impact: 2,
  });
  await rischi.req.dispose();

  await login(page, "admin");
  await page.goto("/risks?tab=risks");
  await page.getByRole("textbox", { name: "Cerca", exact: true }).fill(title);
  await expect(page).toHaveURL(/[?&]q=/);
  await page.getByRole("link", { name: risk.key, exact: true }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(title);
  await page.goBack();
  await expect(page.getByRole("textbox", { name: "Cerca", exact: true })).toHaveValue(title);
  await expect(page.getByRole("link", { name: risk.key, exact: true })).toBeVisible();

  await page.getByRole("tab", { name: "Incidenti" }).click();
  await page.getByLabel("solo aperti").uncheck();
  await page.getByLabel("solo gravi o significativi").check();
  await expect(page).toHaveURL(/severe=true/);
  await page.getByRole("tab", { name: "Cruscotto" }).click();
  await page.goBack();
  await expect(page.getByLabel("solo aperti")).not.toBeChecked();
  await expect(page.getByLabel("solo gravi o significativi")).toBeChecked();
});

test("eliminazione di un'applicazione: si torna al catalogo e con «indietro» non riappare", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const name = uniq("Applicazione da eliminare");
  const app = await call<{ key: string }>(req, "POST", "/api/v1/architecture/applications", { name });
  await login(page, "admin");
  await page.goto("/architecture?tab=applications");
  await page.goto(`/e/${app.key}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(name);
  const del = page.getByTestId("elimina-elemento");
  await del.getByRole("button", { name: "Elimina" }).click();
  await del.getByRole("button", { name: "Elimina" }).click();
  await expect(page).toHaveURL(/\/architecture\?tab=applications/);
  await page.goBack();
  await expect(page).not.toHaveURL(new RegExp(`/e/${app.key}`));
  await expect(page.getByRole("heading", { level: 1, name })).toHaveCount(0);
  await req.dispose();
});
