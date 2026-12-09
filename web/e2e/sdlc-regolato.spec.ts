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
  aggiungiPersona, applicazione, approva, axeGravi, concludiValutazione, nuovaOrganizzazione, passa, risposteDimensione, scriviCampi, valutazioni, type El,
} from "./sdlc-regolato-aiuti";

test.use({ bypassCSP: true });
test.describe.configure({ mode: "serial" });

test.describe("SDLC regolato", () => {
  let slug = "";
  let admin: APIRequestContext;
  let luca = ""; // referente di business, solo portale
  let sicurezza = ""; // team di sicurezza
  let pmo = ""; // sponsor e firma dei cancelli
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
    const me = (await call(admin, "GET", "/api/v1/me")).active_tenant.member_id as string;
    await call(admin, "POST", "/api/v1/teams", { name: "Web", lead_id: me });
    await call(admin, "POST", "/api/v1/architecture/applications/import", {
      csv: "codice,nome,team,criticita\nPORT,Portale clienti,Web,critica\nINT,Gestionale interno,Web,media\n",
    });
    appPortale = await applicazione(admin, "PORT");
    expect(appPortale).toBeTruthy();
    expect(sicurezza && pmo && luca).toBeTruthy();
  });

  test("percorso 1: il progetto grande, dalla dimensione ai documenti e al cancello", async ({ page }) => {
    test.skip(!slug, "serve il test precedente");
    // La richiesta approvata diventa progetto (qui il progetto nasce da zero: la domanda annuale è un'altra guida).
    progetto = await call<El>(admin, "POST", "/api/v1/projects", { title: uniq("Portale clienti"), template: "cascata_sdlc" });
    await call(admin, "PUT", `/api/v1/elements/${progetto.key}/stakeholders/business_owner`, { reason: "prova", member_id: luca });
    await call(admin, "PUT", `/api/v1/elements/${progetto.key}/stakeholders/sponsor`, { reason: "prova", member_id: pmo });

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
  });
});
