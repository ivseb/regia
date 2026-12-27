// Aiuti comuni agli e2e: password di sviluppo (letta da scripts/dev-seed.sh, mai ripetuta
// qui), accesso via API per i test che non provano il login, chiamate API per preparare
// i dati di ogni test, controllo dello scorrimento orizzontale.
import { expect, type APIRequestContext, type Locator, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const seed = readFileSync(resolve(import.meta.dirname, "..", "..", "scripts", "dev-seed.sh"), "utf8");
export const PASSWORD = process.env.REGIA_DEV_PASSWORD || /REGIA_DEV_PASSWORD:-'([^']+)'/.exec(seed)![1];

export type Me = {
  account_id: string;
  tenants: { tenant_id: string; slug: string; name: string }[];
  active_tenant: { tenant_id: string; member_id: string } | null;
};

/** Accede come <who>@demo.test (via API, cookie nel contesto della pagina) nel tenant indicato. */
export async function login(page: Page, who: string, tenant = "demo"): Promise<Me> {
  const r = await page.request.post("/api/v1/auth/login", { data: { email: `${who}@demo.test`, password: PASSWORD } });
  expect(r.ok(), `accesso di ${who}: ${r.status()}`).toBeTruthy();
  let me = (await r.json()) as Me;
  const t = me.tenants.find((x) => x.slug === tenant);
  if (t && me.active_tenant?.tenant_id !== t.tenant_id) {
    const s = await page.request.post("/api/v1/me/tenant", { data: { tenant_id: t.tenant_id } });
    expect(s.ok()).toBeTruthy();
    me = (await s.json()) as Me;
  }
  return me;
}

/** Chiamata API con verifica dell'esito; restituisce il JSON (o null). */
export async function call<T = any>(req: APIRequestContext, method: string, path: string, data?: unknown): Promise<T> {
  const r = await req.fetch(path, { method, data: data === undefined ? undefined : data });
  const body = await r.text();
  expect(r.ok(), `${method} ${path}: ${r.status()} ${body.slice(0, 300)}`).toBeTruthy();
  return (body ? JSON.parse(body) : null) as T;
}

/**
 * Crea un'organizzazione (superamministratore). Le creazioni contemporanee non si scontrano più
 * sul registro di audit (migrazione 0085): nessun nuovo tentativo. Senza la società in cima: le prove
 * danno a ogni persona i ruoli che servono, senza l'appartenenza di tutti come Collaboratore.
 */
export async function createTenant(req: APIRequestContext, name: string, slug: string): Promise<void> {
  const r = await req.post("/api/v1/platform/tenants", { data: { name, slug, company: false } });
  expect(r.ok(), `POST /api/v1/platform/tenants: ${r.status()} ${(await r.text()).slice(0, 300)}`).toBeTruthy();
}

/** Contesto API separato, autenticato come <who> nel tenant demo (per preparare i dati). */
export async function apiAs(
  playwright: { request: { newContext: (o: object) => Promise<APIRequestContext> } },
  baseURL: string,
  who: string,
  tenant = "demo",
) {
  const req = await playwright.request.newContext({ baseURL });
  const r = await req.post("/api/v1/auth/login", { data: { email: `${who}@demo.test`, password: PASSWORD } });
  expect(r.ok(), `accesso API di ${who}`).toBeTruthy();
  const me = (await r.json()) as Me;
  const t = me.tenants.find((x) => x.slug === tenant)!;
  const s = await req.post("/api/v1/me/tenant", { data: { tenant_id: t.tenant_id } });
  expect(s.ok()).toBeTruthy();
  return { req, me: (await s.json()) as Me };
}

/** Suffisso unico per i nomi creati dai test (i test girano in parallelo sullo stesso server). */
export function uniq(prefix: string) {
  return `${prefix} ${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
}

/** Id del membro del tenant con questo nome visualizzato. */
export async function memberId(req: APIRequestContext, name: string): Promise<string> {
  const { items } = await call<{ items: { id: string; display_name: string }[] }>(req, "GET", "/api/v1/members");
  const m = items.find((x) => x.display_name === name);
  expect(m, `membro ${name}`).toBeTruthy();
  return m!.id;
}

/** Nuova richiesta (come chi possiede req), inviata salvo send: false. */
export async function newRequest(
  req: APIRequestContext,
  title: string,
  opts: { send?: boolean; fields?: Record<string, unknown>; extra?: Record<string, unknown> } = {},
) {
  const sponsor = await memberId(req, "Marta Ferri");
  // Il processo di partenza delle organizzazioni nuove chiede, per inviare, la descrizione e l'unità richiedente.
  const units = await call<{ items: { id: string }[] }>(req, "GET", "/api/v1/org/units");
  const c = await call<{ id: string }>(req, "POST", "/api/v1/demand/requests", {
    title,
    description: "Richiesta creata dai test end-to-end.",
    requesting_unit_id: units.items[0]?.id,
    sponsor_id: sponsor,
    fields: { urgenza: "Media", ...opts.fields },
    ...opts.extra,
  });
  if (opts.send !== false) await call(req, "POST", `/api/v1/elements/${c.id}/transitions`, { to: "Inviata" });
  const d = await call<{ element: { key: string } }>(req, "GET", `/api/v1/elements/${c.id}`);
  return { id: c.id, key: d.element.key };
}

/** Passaggi di fase in sequenza (via API). */
export async function advance(req: APIRequestContext, id: string, ...states: string[]) {
  for (const to of states)
    await call(req, "POST", `/api/v1/elements/${id}/transitions`, { to, comment: "Passaggio dei test end-to-end." });
}

/**
 * Aspetta che la rete si fermi, ma non per sempre. Le pagine restano collegate al flusso degli eventi
 * dell'organizzazione e ricaricano i dati quando un'altra prova, in parallelo, cambia qualcosa: sotto
 * carico la rete non resta mai ferma mezzo secondo e l'attesa senza limite consumava tutto il tempo
 * della prova. Qui si aspetta al più qualche secondo e poi si va avanti: i controlli che seguono
 * riprovano da soli.
 */
export async function networkStalled(page: Page, ms = 5000) {
  await page.waitForLoadState("networkidle", { timeout: ms }).catch(() => {});
}

/** «Per Regia sei…» di «Da fare» parte chiuso: lo apre, se serve, e lo restituisce aperto. */
export async function openWhoYouAre(page: Page) {
  const box = page.getByTestId("chi-sei");
  await expect(box).toBeVisible();
  if ((await box.getAttribute("aria-expanded")) === "false") await box.click();
  return page.getByTestId("chi-sei");
}

/** Apre un gruppo chiudibile della pagina (la sezione col titolo dato), se è chiuso. */
export async function openGroup(page: Page, titolo: string) {
  const gruppo = page
    .locator("details")
    .filter({ has: page.getByRole("heading", { name: titolo }) })
    .first();
  await expect(gruppo).toBeVisible();
  if (!(await gruppo.evaluate((e) => (e as HTMLDetailsElement).open))) await gruppo.locator("summary").first().click();
}

/** Portafoglio: il pannello «Simula» (cursore del budget, passi e linea di taglio) parte chiuso. */
export async function openSimulate(page: Page) {
  const b = page.getByTestId("cabina-simula-apri");
  await expect(b).toBeVisible();
  if ((await b.getAttribute("aria-expanded")) === "false") await b.click();
}

/** Un passaggio che sta nel menu «Altro» della scheda (indietro, sospensioni). */
export async function handoffToOther(page: Page, nome: RegExp) {
  await page.getByLabel("Altro: altre azioni").click();
  return page.getByRole("menuitem", { name: nome });
}

/**
 * «Da fare» tiene in vista al più cinque voci per sezione («Mostra tutte (N)») e parte con «In attesa di
 * altri» chiusa: apre tutte le sezioni chiuse e clicca ogni «Mostra tutte (N)», così le prove trovano la
 * voce cercata anche tra le altre. Si chiama dopo `page.goto("/todo")` (o dopo una ricarica).
 */
export async function showAllTodo(page: Page) {
  const sections = page.locator('section[id^="da-fare-"]');
  // Aspetta che la pagina abbia caricato tutte le sezioni (ognuna ha la sua richiesta) prima di cercare i
  // pulsanti: altrimenti una sezione che arriva dopo resta a cinque voci.
  await sections
    .first()
    .waitFor({ timeout: 8000 })
    .catch(() => {});
  await networkStalled(page, 8000);
  for (let giro = 0; giro < 6; giro++) {
    const chiuse = sections.locator('h2 button[aria-expanded="false"]');
    const altre = sections.getByRole("button", { name: /^Mostra tutte \(\d+\)$|^Show all \(\d+\)$/ });
    const n = (await chiuse.count()) + (await altre.count());
    if (n === 0) break;
    while ((await chiuse.count()) > 0) await chiuse.first().click();
    while ((await altre.count()) > 0) await altre.first().click();
  }
}

/**
 * La casa del portale tiene in vista le prime cinque richieste aperte e i primi tre documenti da scrivere
 * («Mostra tutte (N)», «Mostra tutti (N)»): li apre, così le prove trovano la voce cercata anche tra le altre.
 */
export async function showAllPortal(page: Page) {
  const altre = page.getByRole("button", { name: /^Mostra tutt[ei] \(\d+\)$|^Show all \(\d+\)$/ });
  await page
    .getByRole("heading", { level: 2 })
    .first()
    .waitFor({ timeout: 4000 })
    .catch(() => {});
  await networkStalled(page, 3000);
  for (let giro = 0; giro < 4 && (await altre.count()) > 0; giro++) {
    while ((await altre.count()) > 0) await altre.first().click();
  }
}

/**
 * Apre (se è chiusa) la sezione a tendina della scheda il cui titolo contiene `nome`: le sezioni della colonna
 * laterale («Persone e ruoli», «Date», «Collegamenti»…), «Altri dettagli» della Panoramica del progetto e
 * «Chi è coinvolto», «Il lavoro che ne nasce», «Cosa succede dopo», «I numeri per decidere» della richiesta.
 * Idempotente. Restituisce la sezione (`details`).
 */
export async function openSection(page: Page, nome: string | RegExp) {
  const sommario = page.locator("details > summary").filter({ hasText: nome }).first();
  await expect(sommario).toBeVisible();
  await sommario.evaluate((el) => {
    (el.parentElement as HTMLDetailsElement).open = true;
  });
  return sommario.locator("xpath=..");
}

/** Nessuno scorrimento orizzontale della pagina. */
export async function expectNoHorizontalScroll(page: Page) {
  // Subito dopo un cambio di dimensione la pagina si sta ancora risistemando e per un istante può
  // risultare qualche pixel più larga: conta la pagina ferma, quindi si riprova per qualche istante.
  const misura = () =>
    page.evaluate(() => ({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth }));
  await expect
    .poll(
      async () => {
        const { sw, cw } = await misura();
        return sw - cw;
      },
      { timeout: 2000, message: "larghezza del contenuto oltre lo schermo" },
    )
    .toBeLessThanOrEqual(0);
}

/** Alla domanda «Unità responsabile» di un modulo di creazione risponde che l'elemento è di tutta la società. */
export const wholeCompany = (scope: Page | Locator) =>
  scope.getByTestId("owner-unit").getByRole("button", { name: "È di tutta la società" }).click();

/**
 * Sceglie una voce dal selettore comune (web/src/components/select.tsx) al posto di `selectOption`.
 * `voce`: testo esatto (o espressione) della voce, `{ value }` per il valore, `{ index }` per la posizione.
 * `cerca`: testo da scrivere nel campo di ricerca prima di scegliere (liste lunghe e liste del server).
 */
export async function scegli(
  trigger: Locator,
  voce: string | RegExp | { value: string } | { index: number },
  opts: { cerca?: string } = {},
) {
  const page = trigger.page();
  await trigger.click();
  if (opts.cerca !== undefined) await page.getByRole("combobox", { name: /^Cerca/ }).fill(opts.cerca);
  const options = page.getByRole("option");
  let o: Locator;
  if (typeof voce === "string" || voce instanceof RegExp) o = options.filter({ hasText: voce });
  else if ("value" in voce) o = page.locator(`[role=option][data-value="${voce.value}"]`);
  else o = options.nth(voce.index);
  // Una voce con testo uguale a un'altra più lunga: preferisce quella esatta.
  if (typeof voce === "string") {
    const exact = page.getByRole("option", { name: voce, exact: true });
    if ((await exact.count()) > 0) o = exact;
  }
  // L'elenco segue il pulsante: se la pagina si allunga dopo l'apertura (riquadri che arrivano tardi) il pulsante
  // esce dallo schermo e l'elenco con lui. Si riporta in vista il pulsante e si riprova.
  try {
    await o.first().click({ timeout: 4000 });
  } catch {
    await trigger.scrollIntoViewIfNeeded();
    await o.first().click();
  }
  await expect(page.getByRole("listbox")).toHaveCount(0);
}

/**
 * Nel portale, se il passo corrente chiede l'unità richiedente (obbligatoria all'invio nelle organizzazioni
 * nuove) e non è già scelta, sceglie la prima della lista. Nessun effetto negli altri passi.
 */
export async function fillInUnits(page: Page) {
  const unita = page.getByRole("combobox", { name: /Per quale unità/ });
  // Il passo si disegna un attimo dopo il titolo: si aspetta il selettore, se c'è.
  const c = await unita.waitFor({ state: "visible", timeout: 2500 }).then(
    () => true,
    () => false,
  );
  if (!c || (await unita.getAttribute("data-value"))) return;
  await scegli(unita, { index: 1 });
}

/** Un'unità richiedente del tenant (la crea se non ce n'è), per le richieste da inviare: serve un amministratore. */
export async function requesterUnit(admin: APIRequestContext): Promise<string> {
  const { items } = await call<{ items: { id: string }[] }>(admin, "GET", "/api/v1/org/units");
  if (items[0]) return items[0].id;
  return (await call<{ id: string }>(admin, "POST", "/api/v1/org/units", { name: "Area dei test" })).id;
}

/** Valore scelto di un selettore comune (al posto di `toHaveValue`/`inputValue`). */
export async function chosenValue(trigger: Locator): Promise<string> {
  return (await trigger.getAttribute("data-value")) ?? "";
}

/** Indice della Configurazione: a schermo largo i primi gruppi sono aperti e gli altri chiusi; li apre tutti. */
export async function openConfigGroups(page: Page) {
  const chiusi = page.locator('[data-testid^="obiettivo-"] h2 button[aria-expanded="false"]');
  // I gruppi dipendono dal ruolo: si aspetta il primo, qualunque sia.
  await expect(page.locator('[data-testid^="obiettivo-"]').first()).toBeVisible();
  while ((await chiusi.count()) > 0) await chiusi.first().click();
}

/**
 * «Chi approva» con tre o più regole: ognuna parte chiusa (titolo e riassunto). Apre la regola indicata se è
 * chiusa; con meno regole non c'è niente da aprire. Restituisce la regola.
 */
export async function openRuleWhoApproves(politica: Locator) {
  await expect(politica).toBeVisible();
  const apri = politica.getByTestId("chi-approva-apri");
  if ((await apri.count()) > 0 && (await apri.getAttribute("aria-expanded")) === "false") await apri.click();
  return politica;
}
