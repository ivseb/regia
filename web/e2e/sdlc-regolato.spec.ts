// Modello «SDLC regolato» (docs/sdlc-regolato.md): da un'organizzazione vuota, il modello si applica dalla
// schermata «Inizia da qui» e si percorrono i tre casi: il progetto grande, il correttivo e la vulnerabilità
// critica. I passi ripetitivi si preparano via API; i punti da vedere si provano a schermo. Contenuti e nomi
// sono d'esempio. Le regole stanno negli itest (internal/itest/sdlc_regolato_test.go).
//
// Una sola organizzazione per tutto il file, nuova a ogni giro (mai il demo e mai «avvio»): le prove vanno
// in serie perché ognuna parte da ciò che la precedente ha lasciato.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "./fixtures";
import {
  aggiungiPersona, applicazione, approva, chiediGate, concludiValutazione, dichiaraRilascio, inviaScansione, motivo, nuovaOrganizzazione, passa, risposteDimensione, scriviCampi,
  senzaBloccoDiFineAnno, tokenPipeline, valutazioni, type El,
} from "./sdlc-regolato-aiuti";

test.use({ bypassCSP: true });
test.describe.configure({ mode: "serial" });

test.describe("SDLC regolato", () => {
  let slug = "";
  let admin: APIRequestContext;
  let luca = ""; // referente di business, solo portale
  let sicurezza = ""; // team di sicurezza
  let pmo = ""; // sponsor del progetto (firma i cancelli)
  let ufficio = ""; // PMO del progetto (seconda firma dei cancelli del grande)
  let appPortale = "";
  let progetto: El;

  test.beforeAll(async ({ playwright, baseURL }) => {
    const base = await apiAs(playwright, baseURL!, "admin");
    const org = await nuovaOrganizzazione(base.req);
    slug = org.slug;
    await base.req.dispose();
    admin = (await apiAs(playwright, baseURL!, "admin", slug)).req;
  });
  test.afterAll(async () => {
    await admin?.dispose();
  });

  test("organizzazione vuota: il modello si applica dall'anteprima", async ({ page }) => {
    await login(page, "admin", slug);
    if (process.env.SDLC_SOLO_API) {
      await call(admin, "POST", "/api/v1/avvio/modelli/sdlc_regolato", {}); // TEMP: la scheda dell'interfaccia manca ancora
    } else {
      await page.goto("/configurazione/avvio?tab=modelli");
      const scheda = page.getByTestId("modello-sdlc_regolato");
      await expect(scheda).toContainText("SDLC regolato");
      await scheda.getByRole("button", { name: "Vedi cosa crea" }).click();
      const anteprima = page.getByTestId("modello-anteprima");
      await expect(anteprima).toContainText("Tipi di valutazione");
      await expect(anteprima).toContainText("Dimensione del progetto");
      await expect(anteprima).toContainText("Nuove versioni dei processi");
      await page.getByTestId("modello-applica").click();
      await expect(page.getByTestId("modello-applicato")).toBeVisible();
    }

    // Persone e anagrafica di base, via API: un referente di business (solo portale), la sicurezza e un
    // responsabile che firma i cancelli.
    luca = await aggiungiPersona(admin, "richiedente@demo.test", "Luca Neri", ["requester"], "requester");
    sicurezza = await aggiungiPersona(admin, "sicurezza@demo.test", "Giulia Sala", ["assessor", "security_ops"]);
    pmo = await aggiungiPersona(admin, "pmo@demo.test", "Davide Costa", ["editor", "portfolio_manager"]);
    ufficio = await aggiungiPersona(admin, "lead@demo.test", "Paolo Riva", ["editor"]);
    const me = (await call(admin, "GET", "/api/v1/me")).active_tenant.member_id as string;
    await call(admin, "POST", "/api/v1/teams", { name: "Web", lead_id: me });
    await call(admin, "POST", "/api/v1/architecture/applications/import", {
      csv: "codice,nome,team,criticita\nPORT,Portale clienti,Web,critica\nINT,Gestionale interno,Web,media\n",
    });
    appPortale = await applicazione(admin, "PORT");
    expect(appPortale).toBeTruthy();
    expect(sicurezza && pmo && luca && ufficio).toBeTruthy();
  });

  test("percorso 1: il progetto grande, dalla dimensione ai documenti e al cancello", async ({ page }) => {
    test.skip(!slug, "serve il test precedente");
    // La richiesta approvata diventa progetto (qui il progetto nasce da zero: la domanda annuale è un'altra guida).
    progetto = await call<El>(admin, "POST", "/api/v1/projects", { title: uniq("Portale clienti"), template: "cascata_sdlc" });
    await call(admin, "PUT", `/api/v1/elements/${progetto.key}/stakeholders/business_owner`, { reason: "prova", member_id: luca });
    await call(admin, "PUT", `/api/v1/elements/${progetto.key}/stakeholders/sponsor`, { reason: "prova", member_id: pmo });
    await call(admin, "PUT", `/api/v1/elements/${progetto.key}/stakeholders/pmo`, { reason: "prova", member_id: ufficio });

    // 1. Alla nascita si aprono i due questionari; quello di dimensione concluso dice «Grande».
    const alla = await valutazioni(admin, progetto.key);
    expect(alla.map((v) => v.type_key).sort()).toEqual(["coinvolgimento_da", "dimensione_progetto"]);
    const dim = alla.find((v) => v.type_key === "dimensione_progetto")!;
    await concludiValutazione(admin, dim.key, risposteDimensione(true), "grande", "Tutte le risposte sono sì.");
    await login(page, "admin", slug);
    await page.goto(`/e/${progetto.key}`);
    await expect(page.getByText("Grande", { exact: true }).first()).toBeVisible();

    // 2. Il tipo di intervento e l'esposizione calcolano la classe di sicurezza: «Critica».
    await scriviCampi(admin, progetto.key, {
      tipo_intervento: "Prodotto nuovo", esposizione_progetto: "Internet", metodologia: "Cascata", giorni_sviluppo: 100, budget_sviluppo: 200000,
    });
    const el = await call(admin, "GET", `/api/v1/elements/${progetto.key}`);
    expect(el.element.fields.classe_sicurezza).toBe("Critica");
    expect(el.element.fields.giorni_test).toBe(25);
    expect(el.element.fields.budget_automazione).toBe(20000);

    // 3. Le valutazioni aperte seguono dimensione e classe: sicurezza e checklist infrastrutturale.
    const dopo = (await valutazioni(admin, progetto.key)).map((v) => v.type_key);
    expect(dopo).toContain("sicurezza_progetto");
    expect(dopo).toContain("checklist_infrastruttura");
  });

  test("percorso 1: il piano documentale chiede i documenti del grande e il cancello aspetta", async ({ page, playwright, baseURL }) => {
    test.skip(!progetto, "serve il test precedente");
    // Il piano ha bisogno di uno spazio di documentazione dove nascono le pagine: lo si indica una volta.
    await call(admin, "POST", "/api/v1/kb/spaces", { key: "DOC", name: "Documenti di progetto" });
    const cfg = await call<{ rows: unknown[]; settings: Record<string, unknown> }>(admin, "GET", "/api/v1/projects/document-plan");
    await call(admin, "PUT", "/api/v1/projects/document-plan", { rows: cfg.rows, settings: { ...cfg.settings, space_key: "DOC" } });

    // 4. Grande, critico, su Internet: oltre ai documenti di base servono analisi tecnica, strategia di test e rischio di sicurezza.
    await call(admin, "POST", `/api/v1/projects/${progetto.key}/document-plan/recalc`);
    const piano = await call<{ required: number; items: { name: string; page_key: string; status: string }[] }>(admin, "GET", `/api/v1/projects/${progetto.key}/document-plan`);
    const nomi = piano.items.map((d) => d.name);
    for (const n of ["Requisiti di business", "Analisi tecnica", "Strategia di test", "Valutazione del rischio di sicurezza"]) expect(nomi).toContain(n);
    expect(nomi).not.toContain("Statement architetturale"); // la Design Authority non è coinvolta
    expect(nomi).not.toContain("Valutazione d'impatto sulla privacy"); // niente dati personali

    await login(page, "admin", slug);
    await page.goto(`/e/${progetto.key}?scheda=documenti`);
    const doc = page.getByTestId("piano-documentale");
    await expect(doc.getByTestId("piano-documento")).toHaveCount(piano.items.length);
    await expect(doc.getByText("Strategia di test")).toBeVisible();

    // Il cancello della prima fase resta bloccato finché il documento richiesto non è completo.
    await page.goto(`/e/${progetto.key}?scheda=piano`);
    const fasi = page.getByRole("region", { name: "Fasi e cancelli" });
    const requisiti = fasi.getByRole("listitem", { name: "Requisiti" });
    await requisiti.getByRole("button", { name: "Chiedi l'approvazione del cancello" }).click();
    await expect(page.getByRole("alert").filter({ hasText: /fase «Requisiti» ha ancora 1 documenti.*Requisiti di business/ })).toBeVisible();
    await expect(requisiti).toContainText("non ancora chiesta");

    // L'autore scrive il documento e lo segna completo: il cancello si può chiedere.
    const rb = piano.items.find((d) => d.name === "Requisiti di business")!;
    const pagina = await call<{ page: { version: number } }>(admin, "GET", `/api/v1/kb/pages/${rb.page_key}`);
    await call(admin, "PUT", `/api/v1/kb/pages/${rb.page_key}`, { base_version: pagina.page.version, body: "## Obiettivo\nIl portale per i clienti.", note: "Prima stesura" });
    // Il documento ha un approvatore (lo sponsor): va in revisione e lo approva lui.
    await passa(admin, rb.page_key, "In revisione");
    const sp = await apiAs(playwright, baseURL!, "pmo", slug);
    // Revisione e approvazione sono due firme di persone diverse: lo sponsor fa la prima, l'amministratore (d'ufficio) la seconda.
    expect(await approva(sp.req, rb.page_key), "il passo di revisione dello sponsor").toBeGreaterThan(0);
    await sp.req.dispose();
    expect(await approva(admin, rb.page_key), "il passo di approvazione").toBeGreaterThan(0);
    await page.goto(`/e/${progetto.key}?scheda=documenti`);
    await expect(doc.getByTestId("piano-documento").filter({ hasText: "Requisiti di business" })).toContainText("Approvato");
    await page.goto(`/e/${progetto.key}?scheda=piano`);
    await requisiti.getByRole("button", { name: "Chiedi l'approvazione del cancello" }).click();
    await expect(requisiti).toContainText("In approvazione");
    // Il progetto è grande: due firme, lo sponsor e poi il PMO.
    const sponsor = await apiAs(playwright, baseURL!, "pmo", slug);
    expect(await approva(sponsor.req, progetto.key), "la firma dello sponsor").toBe(1);
    await sponsor.req.dispose();
    const pmoApi = await apiAs(playwright, baseURL!, "lead", slug);
    expect(await approva(pmoApi.req, progetto.key), "la firma del PMO").toBe(1);
    await pmoApi.req.dispose();
    await page.reload();
    await expect(requisiti).toContainText("Approvato");
  });

  test("percorso 1: collaudo con la firma del business dal portale e test di sicurezza concluso", async ({ page }) => {
    test.skip(!progetto, "serve il test precedente");
    // 5. Un ciclo di accettazione (UAT) con un caso passato: il referente di business lo firma dal portale.
    const caso = await call(admin, "POST", "/api/v1/testing/cases", { space: "WEB", title: uniq("Ordine con carta"), steps: [{ action: "Paga con la carta", expected: "L'ordine è confermato" }] });
    const nome = uniq("UAT portale");
    const ciclo = await call(admin, "POST", "/api/v1/testing/cycles", { name: nome, application: appPortale, version: "1.0.0", kind: "accettazione", project: progetto.key });
    await call(admin, "POST", `/api/v1/testing/cycles/${ciclo.id}/items`, { cases: [caso.key] });
    const vista = await call(admin, "GET", `/api/v1/testing/cycles/${ciclo.id}`);
    const esecuzione = await call(admin, "POST", `/api/v1/testing/items/${vista.items[0].id}/runs`);
    await call(admin, "PUT", `/api/v1/testing/runs/${esecuzione.id}/steps/1`, { status: "passed" });
    await call(admin, "POST", `/api/v1/testing/runs/${esecuzione.id}/finish`, {});

    await login(page, "admin", slug);
    await page.goto(`/test/cicli/${ciclo.id}`);
    const box = page.getByTestId("accettazione");
    await expect(box).toContainText("Tutti i criteri sono soddisfatti");
    await box.getByRole("button", { name: "Chiedi l'accettazione" }).click();
    await expect(page.getByTestId("accettazione-esito")).toHaveText(/Chiesta/);

    await login(page, "richiedente", slug);
    await page.goto("/portale");
    const da = page.getByTestId("portale-da-decidere");
    await expect(da).toContainText(progetto.key);
    await da.getByRole("link", { name: /Apri e decidi/ }).first().click();
    const firma = page.getByTestId("portale-firma");
    await expect(firma).toContainText(nome);
    await firma.getByLabel("Nota").fill("Provato dal mio reparto.");
    await firma.getByRole("button", { name: "Firma" }).click();
    await expect(page.getByTestId("firma-registrata")).toBeVisible();
    expect((await call(admin, "GET", `/api/v1/testing/cycles/${ciclo.id}`)).acceptance.status).toBe("signed");

    // 6. Il test di sicurezza del progetto: richiesto, preparato, eseguito e concluso con un esito.
    const pt = await call(admin, "POST", "/api/v1/security-tests", {
      kind: "pentest", applications: [appPortale], project: progetto.key, provider: "Fornitore di prova", window_from: "2027-03-01", window_to: "2027-03-05",
    });
    await call(admin, "POST", `/api/v1/security-tests/${pt.key}/transitions`, { to: "In preparazione" });
    const lista = await call<{ items: { ordinal: number }[] }>(admin, "GET", `/api/v1/security-tests/${pt.key}/checklist`);
    for (const v of lista.items) await call(admin, "PUT", `/api/v1/security-tests/${pt.key}/checklist/${v.ordinal}`, { done: true });
    await call(admin, "POST", `/api/v1/security-tests/${pt.key}/transitions`, { to: "In esecuzione" });
    await call(admin, "PATCH", `/api/v1/security-tests/${pt.key}`, { outcome: "superato", report_url: "https://esempio.test/rapporto-pentest.pdf" });
    await call(admin, "POST", `/api/v1/security-tests/${pt.key}/transitions`, { to: "Concluso" });
    await login(page, "admin", slug);
    await page.goto(`/sicurezza/test/${pt.key}`);
    await expect(page.getByRole("region", { name: "Il test" })).toContainText("Concluso");
  });

  test("percorso 1: il change normale ad alto rischio va al CAB, il gate diventa verde e il rilascio entra in osservazione", async ({ page, playwright, baseURL }) => {
    test.skip(!progetto, "serve il test precedente");
    await senzaBloccoDiFineAnno(admin);
    const ci = await tokenPipeline(admin, playwright, baseURL!);
    const servizio = { name: "portale-clienti", repository: "esempio/portale-clienti", application: "PORT" };
    await inviaScansione(ci, servizio, "1.0.0", [{ id: "CVE-2026-10001", severity: "low", package: "libesempio", version: "1.0" }]);

    // 7. Un change normale su Internet, impatto alto: il rischio è alto e senza autorizzazione il gate è rosso.
    const ore = (n: number) => new Date(Date.now() + n * 3_600_000).toISOString();
    const chg = await call(admin, "POST", "/api/v1/changes", {
      title: uniq("Nuovo portale clienti"), class: "Normale", applications: ["PORT"], window_start: ore(-1), window_end: ore(3),
      fields: { tipo_intervento: "Prodotto nuovo", impatto_change: "Alto", esposizione_change: "Alto", strategia_rollback: "Si ripristina la versione precedente e il salvataggio del database." },
    });
    expect(chg.risk).toBe("Alto");
    const richiesta = { application: "PORT", environment: "production", version: "1.0.0", change: chg.number as string };
    const prima = await chiediGate(ci, richiesta);
    expect(prima.status).toBe(409);
    expect(motivo(prima, "change_approved").status).toBe("fail");

    // Chiesta l'autorizzazione, il rischio alto va al CAB: la seduta ha già il punto all'ordine del giorno.
    await passa(admin, chg.key, "In autorizzazione");
    const dettaglio = await call<{ approvals: { steps: { approver: string }[] }[] }>(admin, "GET", `/api/v1/elements/${chg.key}`);
    expect(dettaglio.approvals[0].steps[0].approver).toContain("CAB");
    const organi = await call<{ items: { id: string; kind: string }[] }>(admin, "GET", "/api/v1/governance/bodies");
    const cab = organi.items.find((o) => o.kind === "cab")!;
    const seduta = await call<{ id: string }>(admin, "POST", "/api/v1/governance/meetings", {
      body_id: cab.id, title: uniq("CAB del mese"), scheduled_at: new Date(Date.now() + 3 * 86_400_000).toISOString(),
    });
    await login(page, "admin", slug);
    await page.goto(`/governance/sedute/${seduta.id}`);
    await expect(page.getByText("Ordine del giorno", { exact: false }).first()).toBeVisible();
    await expect(page.getByText(chg.title as string)).toBeVisible();
    await expect(page.getByText("attende la decisione dell'organo")).toBeVisible();
    await expectNoHorizontalScroll(page);

    // Il CAB si riunisce e approva: il change è autorizzato e il gate passa.
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/status`, { status: "convened" });
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/status`, { status: "held" });
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/items/${chg.key}/decision`, { decision: "approved", note: "Approvato con la finestra indicata." });
    expect((await call(admin, "GET", `/api/v1/elements/${chg.key}`)).element.state).toBe("Autorizzato");
    const dopo = await chiediGate(ci, richiesta);
    expect(dopo.status, JSON.stringify(dopo.reasons)).toBe(200);
    expect(dopo.result).toBe("pass");

    // 8. Il rilascio in produzione porta il change in osservazione; si registrano le verifiche dopo il rilascio.
    await dichiaraRilascio(ci, servizio, "1.0.0", "production", { change: chg.number });
    await expect.poll(async () => (await call(admin, "GET", `/api/v1/elements/${chg.key}`)).element.state).toBe("In osservazione");
    const ver = await call<{ items: { id: string }[] }>(admin, "GET", `/api/v1/changes/${chg.key}/verifications`);
    expect(ver.items.length).toBeGreaterThan(0);
    for (const v of ver.items) await call(admin, "PUT", `/api/v1/changes/${chg.key}/verifications`, { items: [{ id: v.id, outcome: "ok", note: "Controllato dopo il rilascio." }] });
    await page.goto(`/e/${chg.key}`);
    await expect(page.getByTestId("change-section")).toBeVisible();
    await expect(page.getByText("In osservazione").first()).toBeVisible();
    await ci.dispose();
  });
});
