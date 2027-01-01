// Modello «SDLC regolato» (docs/regulated-sdlc.md): da un'organizzazione vuota, il modello si applica dalla
// schermata «Inizia da qui» e si percorrono i tre casi: il progetto grande, il correttivo e la vulnerabilità
// critica. I passi ripetitivi si preparano via API; i punti da vedere si provano a schermo. Contenuti e nomi
// sono d'esempio. Le regole stanno negli itest (internal/itest/engine_sdlc_regulated_test.go).
//
// Una sola organizzazione per tutto il file, nuova a ogni giro (mai il demo e mai «avvio»): le prove vanno
// in serie perché ognuna parte da ciò che la precedente ha lasciato.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, networkStalled, uniq } from "../fixtures";
import {
  addPerson,
  applicazione,
  approva,
  axeSevere,
  askGate,
  concludeAssessment,
  declareRelease,
  sendScan,
  motivo,
  newOrganization,
  passes,
  dimensionAnswers,
  writeFields,
  nextModelEvening,
  withoutYearEndLock,
  tokenPipeline,
  uatSigned,
  valutazioni,
  type El,
} from "../sdlc-regulated-helpers";

test.use({ bypassCSP: true });
test.describe.configure({ mode: "serial" });

test.describe("SDLC regolato", () => {
  let slug = "";
  let admin: APIRequestContext;
  let luca = ""; // referente di business, solo portale
  let sicurezza = ""; // team di sicurezza
  let pmo = ""; // sponsor del progetto (firma i cancelli)
  let ufficio = ""; // PMO del progetto (seconda firma dei cancelli del grande)
  let appPortal = "";
  let progetto: El;
  let normalChange = "";

  test.beforeAll(async ({ playwright, baseURL }) => {
    const base = await apiAs(playwright, baseURL!, "admin");
    const org = await newOrganization(base.req);
    slug = org.slug;
    await base.req.dispose();
    admin = (await apiAs(playwright, baseURL!, "admin", slug)).req;
  });
  test.afterAll(async () => {
    await admin?.dispose();
  });

  test("organizzazione vuota: il modello si applica dall'anteprima", async ({ page }) => {
    await login(page, "admin", slug);
    await page.goto("/settings/setup");
    await page.getByTestId("avvio-scelta-regulated").check();
    await page.getByRole("button", { name: "Vedi che cosa si prepara" }).click();
    const anteprima = page.getByTestId("modello-anteprima");
    for (const sezione of [
      "Tipi di valutazione",
      "Modelli di piano",
      "Piano documentale",
      "Chi approva",
      "Gate di rilascio",
      "Classi di deroga",
      "Modelli di change standard",
    ]) {
      await expect(anteprima, sezione).toContainText(sezione);
    }
    await expect(anteprima).toContainText("Dimensione del progetto");
    await expect(anteprima).toContainText("Progetto correttivo");
    // La pagina aggiunge anche «Dal demand al progetto»; qui si prova il solo processo regolato.
    await call(admin, "POST", "/api/v1/setup/models/regulated_sdlc");
    await expectNoHorizontalScroll(page);

    // Persone e anagrafica di base, via API: un referente di business (solo portale), la sicurezza e un
    // responsabile che firma i cancelli.
    luca = await addPerson(admin, "richiedente@demo.test", "Luca Neri", ["requester"], "requester");
    sicurezza = await addPerson(admin, "sicurezza@demo.test", "Giulia Sala", ["assessor", "security_ops"]);
    pmo = await addPerson(admin, "pmo@demo.test", "Davide Costa", ["editor", "portfolio_manager"]);
    ufficio = await addPerson(admin, "lead@demo.test", "Paolo Riva", ["editor"]);
    const me = (await call(admin, "GET", "/api/v1/me")).active_tenant.member_id as string;
    await call(admin, "POST", "/api/v1/teams", { name: "Web", lead_id: me });
    await call(admin, "POST", "/api/v1/architecture/applications/import", {
      csv: "codice,nome,team,criticita\nPORT,Portale clienti,Web,critica\nINT,Gestionale interno,Web,media\n",
    });
    appPortal = await applicazione(admin, "PORT");
    expect(appPortal).toBeTruthy();
    expect(sicurezza && pmo && luca && ufficio).toBeTruthy();
  });

  test("percorso 1: il progetto grande, dalla dimensione ai documenti e al cancello", async ({ page }) => {
    test.skip(!slug, "serve il test precedente");
    // La richiesta approvata diventa progetto (qui il progetto nasce da zero: la domanda annuale è un'altra guida).
    progetto = await call<El>(admin, "POST", "/api/v1/projects", {
      title: uniq("Portale clienti"),
      template: "waterfall_sdlc",
    });
    await call(admin, "PUT", `/api/v1/elements/${progetto.key}/stakeholders/business_owner`, {
      reason: "prova",
      member_id: luca,
    });
    await call(admin, "PUT", `/api/v1/elements/${progetto.key}/stakeholders/sponsor`, {
      reason: "prova",
      member_id: pmo,
    });
    await call(admin, "PUT", `/api/v1/elements/${progetto.key}/stakeholders/pmo`, {
      reason: "prova",
      member_id: ufficio,
    });

    // 1. Alla nascita si aprono i due questionari; quello di dimensione concluso dice «Grande».
    const alla = await valutazioni(admin, progetto.key);
    expect(alla.map((v) => v.type_key).sort()).toEqual(["da_involvement", "project_size"]);
    const dim = alla.find((v) => v.type_key === "project_size")!;
    await concludeAssessment(admin, dim.key, dimensionAnswers(true), "large", "Tutte le risposte sono sì.");
    await login(page, "admin", slug);
    await page.goto(`/e/${progetto.key}`);
    await expect(page.getByText("Grande", { exact: true }).first()).toBeVisible();

    // 2. Il tipo di intervento e l'esposizione calcolano la classe di sicurezza: «Critica».
    await writeFields(admin, progetto.key, {
      tipo_intervento: "Prodotto nuovo",
      project_exposure: "Internet",
      methodology: "Cascata",
      development_days: 100,
      development_budget: 200000,
    });
    const el = await call(admin, "GET", `/api/v1/elements/${progetto.key}`);
    expect(el.element.fields.security_class).toBe("Critica");
    expect(el.element.fields.test_days).toBe(25);
    expect(el.element.fields.automation_budget).toBe(20000);

    // 3. Le valutazioni aperte seguono dimensione e classe: sicurezza e checklist infrastrutturale.
    const dopo = (await valutazioni(admin, progetto.key)).map((v) => v.type_key);
    expect(dopo).toContain("project_security");
    expect(dopo).toContain("infrastructure_checklist");
  });

  test("percorso 1: il piano documentale chiede i documenti del grande e il cancello aspetta", async ({
    page,
    playwright,
    baseURL,
  }) => {
    test.skip(!progetto, "serve il test precedente");
    // Il modello crea lo spazio dei documenti dei progetti: le pagine nascono lì.
    // 4. Grande, critico, su Internet: oltre ai documenti di base servono analisi tecnica, strategia di test e rischio di sicurezza.
    await call(admin, "POST", `/api/v1/projects/${progetto.key}/document-plan/recalc`);
    const piano = await call<{ required: number; items: { name: string; page_key: string; status: string }[] }>(
      admin,
      "GET",
      `/api/v1/projects/${progetto.key}/document-plan`,
    );
    const nomi = piano.items.map((d) => d.name);
    for (const n of [
      "Requisiti di business",
      "Analisi tecnica",
      "Strategia di test",
      "Valutazione del rischio di sicurezza",
    ])
      expect(nomi).toContain(n);
    expect(nomi).not.toContain("Statement architetturale"); // la Design Authority non è coinvolta
    expect(nomi).not.toContain("Valutazione d'impatto sulla privacy"); // niente dati personali

    await login(page, "admin", slug);
    await page.goto(`/e/${progetto.key}?tab=documents`);
    const doc = page.getByTestId("piano-documentale");
    await expect(doc.getByTestId("piano-documento")).toHaveCount(piano.items.length);
    await expect(doc.getByText("Strategia di test")).toBeVisible();

    // Il cancello della prima fase resta bloccato finché il documento richiesto non è completo.
    await page.goto(`/e/${progetto.key}?tab=plan`);
    const fasi = page.getByRole("region", { name: "Fasi e cancelli" });
    const requisiti = fasi.getByRole("listitem", { name: "Requisiti" });
    await requisiti.getByRole("button", { name: "Chiedi l'approvazione del cancello" }).click();
    await expect(
      requisiti
        .getByRole("alert")
        .filter({ hasText: "Prima di chiedere l'approvazione va completato questo documento" })
        .getByRole("link", { name: "Requisiti di business" }),
    ).toBeVisible();
    await expect(requisiti).toContainText("non ancora chiesta");

    // L'autore scrive il documento e lo segna completo: il cancello si può chiedere.
    const rb = piano.items.find((d) => d.name === "Requisiti di business")!;
    const pagina = await call<{ page: { version: number } }>(admin, "GET", `/api/v1/kb/pages/${rb.page_key}`);
    await call(admin, "PUT", `/api/v1/kb/pages/${rb.page_key}`, {
      base_version: pagina.page.version,
      body: "## Obiettivo\nIl portale per i clienti.",
      note: "Prima stesura",
    });
    // Il documento ha un approvatore (lo sponsor): va in revisione e lo approva lui.
    await passes(admin, rb.page_key, "In revisione");
    const sp = await apiAs(playwright, baseURL!, "pmo", slug);
    // Una firma sola: quella dello sponsor, che è l'approvatore del documento.
    expect(await approva(sp.req, rb.page_key), "la firma dello sponsor").toBeGreaterThan(0);
    await sp.req.dispose();
    await page.goto(`/e/${progetto.key}?tab=documents`);
    await expect(doc.getByTestId("piano-documento").filter({ hasText: "Requisiti di business" })).toContainText(
      "Approvato",
    );
    await page.goto(`/e/${progetto.key}?tab=plan`);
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
    const obiettivo = await call(admin, "POST", "/api/v1/work/spaces/" + "WEB" + "/items", {
      type: "story",
      title: uniq("Obiettivo del collaudo"),
    });
    const caso = await call(admin, "POST", "/api/v1/testing/cases", {
      verifies: [obiettivo.key],
      space: "WEB",
      title: uniq("Ordine con carta"),
      steps: [{ action: "Paga con la carta", expected: "L'ordine è confermato" }],
    });
    const nome = uniq("UAT portale");
    const ciclo = await call(admin, "POST", "/api/v1/testing/cycles", {
      name: nome,
      application: appPortal,
      version: "1.0.0",
      kind: "acceptance",
      project: progetto.key,
    });
    await call(admin, "POST", `/api/v1/testing/cycles/${ciclo.id}/items`, { cases: [caso.key] });
    const vista = await call(admin, "GET", `/api/v1/testing/cycles/${ciclo.id}`);
    const esecuzione = await call(admin, "POST", `/api/v1/testing/items/${vista.items[0].id}/runs`);
    await call(admin, "PUT", `/api/v1/testing/runs/${esecuzione.id}/steps/1`, { status: "passed" });
    await call(admin, "POST", `/api/v1/testing/runs/${esecuzione.id}/finish`, {});

    await login(page, "admin", slug);
    await page.goto(`/test/cycles/${ciclo.id}`);
    const box = page.getByTestId("acceptance");
    await expect(box).toContainText("Tutti i criteri sono soddisfatti");
    await box.getByRole("button", { name: "Chiedi l'accettazione" }).click();
    await expect(page.getByTestId("accettazione-esito")).toHaveText(/Chiesta/);

    await login(page, "richiedente", slug);
    await page.goto("/portal");
    const da = page.getByTestId("portale-da-decidere");
    await expect(da).toContainText(progetto.key);
    await da
      .getByRole("link", { name: /Apri e decidi/ })
      .first()
      .click();
    const firma = page.getByTestId("portale-firma");
    await expect(firma).toContainText(nome);
    await firma.getByLabel("Nota").fill("Provato dal mio reparto.");
    await firma.getByRole("button", { name: "Firma" }).click();
    await page.getByTestId("firma-conferma").getByRole("button", { name: "Sì, firmo" }).click();
    await expect(page.getByTestId("firma-registrata")).toBeVisible();
    expect((await call(admin, "GET", `/api/v1/testing/cycles/${ciclo.id}`)).acceptance.status).toBe("signed");

    // 6. Il test di sicurezza del progetto: richiesto, preparato, eseguito e concluso con un esito.
    const pt = await call(admin, "POST", "/api/v1/security-tests", {
      kind: "pentest",
      applications: [appPortal],
      project: progetto.key,
      provider: "Fornitore di prova",
      window_from: "2027-03-01",
      window_to: "2027-03-05",
    });
    await call(admin, "POST", `/api/v1/security-tests/${pt.key}/transitions`, { to: "In preparazione" });
    const lista = await call<{ items: { ordinal: number }[] }>(
      admin,
      "GET",
      `/api/v1/security-tests/${pt.key}/checklist`,
    );
    for (const v of lista.items)
      await call(admin, "PUT", `/api/v1/security-tests/${pt.key}/checklist/${v.ordinal}`, { done: true });
    await call(admin, "POST", `/api/v1/security-tests/${pt.key}/transitions`, { to: "In esecuzione" });
    await call(admin, "PATCH", `/api/v1/security-tests/${pt.key}`, {
      outcome: "passed",
      report_url: "https://esempio.test/rapporto-pentest.pdf",
    });
    await call(admin, "POST", `/api/v1/security-tests/${pt.key}/transitions`, { to: "Concluso" });
    await login(page, "admin", slug);
    await page.goto(`/security/test/${pt.key}`);
    await expect(page.getByRole("region", { name: "Il test" })).toContainText("Concluso");
  });

  test("percorso 1: il change normale ad alto rischio va al CAB, il gate diventa verde e il rilascio entra in osservazione", async ({
    page,
    playwright,
    baseURL,
  }) => {
    test.skip(!progetto, "serve il test precedente");
    await withoutYearEndLock(admin);
    const ci = await tokenPipeline(admin, playwright, baseURL!);
    const servizio = { name: "portale-clienti", repository: "esempio/portale-clienti", application: "PORT" };
    await sendScan(ci, servizio, "1.0.0", [
      { id: "CVE-2026-10001", severity: "low", package: "libesempio", version: "1.0" },
    ]);

    // 7. Un change normale su Internet, impatto alto: il rischio è alto e senza autorizzazione il gate è rosso.
    const ore = (n: number) => new Date(Date.now() + n * 3_600_000).toISOString();
    const chg = await call(admin, "POST", "/api/v1/changes", {
      title: uniq("Nuovo portale clienti"),
      class: "Normale",
      applications: ["PORT"],
      window_start: ore(-1),
      window_end: ore(3),
      fields: {
        tipo_intervento: "Prodotto nuovo",
        impatto_change: "Alto",
        esposizione_change: "Alto",
        strategia_rollback: "Si ripristina la versione precedente e il salvataggio del database.",
      },
    });
    expect(chg.risk).toBe("Alto");
    normalChange = chg.key;
    const richiesta = {
      application: "PORT",
      environment: "production",
      version: "1.0.0",
      change: chg.number as string,
    };
    const prima = await askGate(ci, richiesta);
    expect(prima.status).toBe(409);
    expect(motivo(prima, "change_approved").status).toBe("fail");

    // Chiesta l'autorizzazione, il rischio alto va al CAB: la seduta ha già il punto all'ordine del giorno.
    await passes(admin, chg.key, "In autorizzazione");
    const dettaglio = await call<{ approvals: { steps: { approver: string }[] }[] }>(
      admin,
      "GET",
      `/api/v1/elements/${chg.key}`,
    );
    expect(dettaglio.approvals[0].steps[0].approver).toContain("CAB");
    const organi = await call<{ items: { id: string; kind: string; name: string }[] }>(
      admin,
      "GET",
      "/api/v1/governance/bodies",
    );
    const cab = organi.items.find((o) => o.kind === "cab")!;
    // Il comitato nasce senza nessuno: prima di riunirlo ci si mettono le persone.
    const io = (await call(admin, "GET", "/api/v1/me")).active_tenant.member_id as string;
    await call(admin, "PATCH", `/api/v1/governance/bodies/${cab.id}`, {
      name: cab.name,
      kind: "cab",
      chair_id: io,
      quorum: 1,
      members: [],
    });
    const seduta = await call<{ id: string }>(admin, "POST", "/api/v1/governance/meetings", {
      body_id: cab.id,
      title: uniq("CAB del mese"),
      scheduled_at: new Date(Date.now() + 3 * 86_400_000).toISOString(),
    });
    await login(page, "admin", slug);
    await page.goto(`/governance/meetings/${seduta.id}`);
    await expect(page.getByText("Ordine del giorno", { exact: false }).first()).toBeVisible();
    await expect(page.locator("ol").getByText(chg.title as string)).toBeVisible();
    await expect(page.getByText("attende la decisione dell'organo")).toBeVisible();
    await expectNoHorizontalScroll(page);

    // Il CAB si riunisce e approva: il change è autorizzato e il gate passa.
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/status`, { status: "convened" });
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/status`, { status: "held" });
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/items/${chg.key}/decision`, {
      decision: "approved",
      note: "Approvato con la finestra indicata.",
    });
    expect((await call(admin, "GET", `/api/v1/elements/${chg.key}`)).element.state).toBe("Autorizzato");
    const dopo = await askGate(ci, richiesta);
    expect(dopo.status, JSON.stringify(dopo.reasons)).toBe(200);
    expect(dopo.result).toBe("pass");

    // 8. Il rilascio in produzione porta il change in osservazione; si registrano le verifiche dopo il rilascio.
    await declareRelease(ci, servizio, "1.0.0", "production", { change: chg.number });
    await expect
      .poll(async () => (await call(admin, "GET", `/api/v1/elements/${chg.key}`)).element.state)
      .toBe("In osservazione");
    const ver = await call<{ items: { id: string }[] }>(admin, "GET", `/api/v1/changes/${chg.key}/verifications`);
    expect(ver.items.length).toBeGreaterThan(0);
    for (const v of ver.items)
      await call(admin, "PUT", `/api/v1/changes/${chg.key}/verifications`, {
        items: [{ id: v.id, outcome: "ok", note: "Controllato dopo il rilascio." }],
      });
    await page.goto(`/e/${chg.key}`);
    await expect(page.getByTestId("change-section")).toBeVisible();
    await expect(page.getByText("In osservazione").first()).toBeVisible();
    await ci.dispose();
  });

  let correttivo: El;

  test("percorso 2: il correttivo segue la variante corta, con quattro documenti e il suo modello di piano", async ({
    page,
  }) => {
    test.skip(!slug, "serve il test dell'applicazione del modello");
    correttivo = await call<El>(admin, "POST", "/api/v1/projects", {
      title: uniq("Correzione del calcolo"),
      template: "corrective",
    });
    await call(admin, "PUT", `/api/v1/elements/${correttivo.key}/stakeholders/business_owner`, {
      reason: "prova",
      member_id: luca,
    });
    // La metodologia «Correttiva» porta il progetto nella variante del processo.
    await writeFields(admin, correttivo.key, {
      methodology: "Correttiva",
      tipo_intervento: "Correttivo",
      project_exposure: "Internet",
    });
    const el = await call(admin, "GET", `/api/v1/elements/${correttivo.key}`);
    expect(el.process.key).toBe("project_corrective");
    expect(el.element.fields.security_class).toBe("Medio-bassa"); // un correttivo non alza la classe

    // Il piano ha le quattro fasi della correzione e il cancello sul collaudo.
    const piano = await call<{ phases: { name: string }[] }>(admin, "GET", `/api/v1/projects/${correttivo.key}/plan`);
    expect(piano.phases.map((f) => f.name)).toEqual(["Analisi", "Correzione", "Test", "Rilascio"]);

    // Solo quattro documenti, nessuno dei requisiti di business.
    await call(admin, "POST", `/api/v1/projects/${correttivo.key}/document-plan/recalc`);
    const docs = await call<{ items: { name: string; no_longer_required: boolean }[] }>(
      admin,
      "GET",
      `/api/v1/projects/${correttivo.key}/document-plan`,
    );
    expect(
      docs.items
        .filter((d) => !d.no_longer_required)
        .map((d) => d.name)
        .sort(),
    ).toEqual([
      "Analisi del difetto",
      "Chiusura della correzione",
      "Esito dei test di regressione",
      "Note di rilascio della correzione",
    ]);
    await login(page, "admin", slug);
    await page.goto(`/e/${correttivo.key}?tab=documents`);
    const requested = page
      .getByTestId("piano-documentale")
      .getByTestId("piano-documento")
      .filter({ hasNotText: "Non più richiesto" });
    await expect(requested).toHaveCount(4);
    await expect(requested.filter({ hasText: "Requisiti di business" })).toHaveCount(0);
    await page.goto(`/e/${correttivo.key}?tab=plan`);
    await expect(page.getByRole("region", { name: "Fasi e cancelli" }).getByRole("listitem")).toHaveCount(4);
  });

  // Il correttivo nasce nel processo standard e diventa correttivo quando il PM sceglie la metodologia: la regola del
  // processo standard sul cambio di metodologia apre la valutazione di sicurezza. Restano aperti i questionari nati con
  // il progetto (dimensione, Design Authority): li chiude il team, il cancello del correttivo non li chiede.
  test("percorso 2: il correttivo deciso dopo la nascita apre la valutazione di sicurezza", async () => {
    test.skip(!correttivo, "serve il test precedente");
    expect((await valutazioni(admin, correttivo.key)).map((v) => v.type_key)).toContain("project_security");
  });

  // Nella scheda una scelta si salva con un clic; se però cambia il processo e chiude valutazioni, prima si conferma.
  test("percorso 2: scegliere «Correttiva» con un clic chiede conferma, perché cambia il processo", async ({
    page,
  }) => {
    test.skip(!slug, "serve il test dell'applicazione del modello");
    const p = await call<El>(admin, "POST", "/api/v1/projects", { title: uniq("Da correggere con un clic") });
    await writeFields(admin, p.key, { methodology: "Cascata" });
    await login(page, "admin", slug);
    await page.goto(`/e/${p.key}`);
    const apri = page.getByRole("button", { name: /^Modifica Metodologia/ });
    const choices = page.getByRole("group", { name: "Metodologia", exact: true });
    const conferma = page.getByTestId("campo-conferma");
    await apri.click();
    await choices.getByRole("button", { name: "Correttiva", exact: true }).click();
    await expect(conferma).toContainText("Cambiare «Metodologia» cambia anche altro");
    await expect(conferma).toContainText("Il processo passa da «");
    await expect(conferma).toContainText(/valutazion[ei] apert[ea]/);
    // «Annulla» lascia tutto com'era.
    await conferma.getByRole("button", { name: "Annulla", exact: true }).click();
    await expect(conferma).toHaveCount(0);
    await expect(apri).toContainText("Cascata");
    expect((await call(admin, "GET", `/api/v1/elements/${p.key}`)).process.key).not.toBe("project_corrective");
    // «Cambia lo stesso» lo fa.
    await apri.click();
    await choices.getByRole("button", { name: "Correttiva", exact: true }).click();
    await conferma.getByRole("button", { name: "Cambia lo stesso" }).click();
    await expect(conferma).toHaveCount(0);
    await expect(apri).toContainText("Correttiva");
    expect((await call(admin, "GET", `/api/v1/elements/${p.key}`)).process.key).toBe("project_corrective");
  });

  test("percorso 2: il CAB approva il modello standard e il change del correttivo passa senza riunione", async ({
    page,
  }) => {
    test.skip(!correttivo, "serve il test precedente");
    // I due modelli d'esempio nascono in bozza: il catalogo è vuoto finché il CAB non ne approva uno.
    const modelli = await call<{ items: { key: string; title: string; state: string; active: boolean }[] }>(
      admin,
      "GET",
      "/api/v1/change-models",
    );
    expect(modelli.items.length).toBe(2);
    expect(modelli.items.every((m) => m.state === "Bozza" && !m.active)).toBe(true);
    const modello = modelli.items.find((m) => m.title === "Modifica di un parametro di configurazione")!;
    await passes(admin, modello.key, "In approvazione");

    // La seduta del CAB ha il modello all'ordine del giorno; il comitato lo approva.
    const organi = await call<{ items: { id: string; kind: string }[] }>(admin, "GET", "/api/v1/governance/bodies");
    const cab = organi.items.find((o) => o.kind === "cab")!;
    const seduta = await call<{ id: string; items: { key: string }[] }>(admin, "POST", "/api/v1/governance/meetings", {
      body_id: cab.id,
      title: uniq("CAB per il modello"),
      scheduled_at: new Date(Date.now() + 2 * 86_400_000).toISOString(),
    });
    expect(seduta.items.map((i) => i.key)).toContain(modello.key);
    await login(page, "admin", slug);
    await page.goto(`/governance/meetings/${seduta.id}`);
    await expect(page.getByText(modello.title).first()).toBeVisible();
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/status`, { status: "convened" });
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/status`, { status: "held" });
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/items/${modello.key}/decision`, {
      decision: "approved",
      note: "Vale per le modifiche di configurazione.",
    });
    expect((await call(admin, "GET", `/api/v1/change-models/${modello.key}`)).active).toBe(true);

    // Il change standard del correttivo segue il modello, nella serata prevista: si autorizza da solo.
    const serata = nextModelEvening();
    const chg = await call(admin, "POST", "/api/v1/changes", {
      title: uniq("Correzione del parametro di calcolo"),
      class: "Standard",
      applications: ["PORT"],
      window_start: serata.start,
      window_end: serata.end,
      fields: {
        tipo_intervento: "Configurazione",
        impatto_change: "Basso",
        esposizione_change: "Basso",
        strategia_rollback: "Si ripristina il valore precedente.",
        modello_standard: modello.key,
      },
    });
    await passes(admin, chg.key, "Autorizzato");
    expect((await call(admin, "GET", `/api/v1/elements/${chg.key}`)).element.state).toBe("Autorizzato");
    await page.goto(`/e/${chg.key}`);
    await expect(page.getByTestId("change-guide")).toContainText("Autorizzazione registrata");

    // Nessuna riunione: nessuna richiesta di approvazione e nessun punto in una seduta nuova.
    expect((await call(admin, "GET", `/api/v1/elements/${chg.key}`)).approvals).toHaveLength(0);
    const next = await call<{ id: string; items: { key: string }[] }>(admin, "POST", "/api/v1/governance/meetings", {
      body_id: cab.id,
      title: uniq("CAB successivo"),
      scheduled_at: new Date(Date.now() + 9 * 86_400_000).toISOString(),
    });
    expect(next.items.map((i) => i.key)).not.toContain(chg.key);
    await page.goto(`/governance/meetings/${next.id}`);
    await expect(page.getByText("Ordine del giorno", { exact: false }).first()).toBeVisible();
    await expect(page.getByText(chg.title as string)).toHaveCount(0);
  });

  test("percorso 3: una CVE critica in produzione, la correzione d'emergenza e il gate che diventa verde", async ({
    page,
    playwright,
    baseURL,
  }) => {
    test.skip(!progetto, "serve il percorso 1: la versione 1.0.0 è già in produzione");
    await withoutYearEndLock(admin);
    const ci = await tokenPipeline(admin, playwright, baseURL!);
    const servizio = { name: "portale-clienti", repository: "esempio/portale-clienti", application: "PORT" };
    const critica = {
      id: "CVE-2026-20001",
      severity: "critical",
      package: "libautenticazione",
      version: "2.3",
      fixed_in: "2.4",
    };

    // Il rapporto della pipeline mette una CVE critica sulla versione in produzione.
    await sendScan(ci, servizio, "1.0.0", [critica], 0.1);
    await expect
      .poll(
        async () =>
          (await call<{ total: number }>(admin, "GET", `/api/v1/devsecops/vuln/items?q=${critica.id}&stage=all`)).total,
        { timeout: 20_000 },
      )
      .toBe(1);

    // Il change d'emergenza chiede la correzione: va al CAB ristretto, che decide subito.
    const ore = (n: number) => new Date(Date.now() + n * 3_600_000).toISOString();
    const chg = await call(admin, "POST", "/api/v1/changes", {
      title: uniq("Correzione della libreria di autenticazione"),
      class: "Emergenza",
      applications: ["PORT"],
      window_start: ore(-1),
      window_end: ore(3),
      fields: {
        tipo_intervento: "Aggiornamento di sicurezza",
        impatto_change: "Medio",
        esposizione_change: "Alto",
        strategia_rollback: "Si torna alla versione 1.0.0.",
      },
    });
    await passes(admin, chg.key, "In autorizzazione");
    const det = await call<{ approvals: { steps: { approver: string }[] }[] }>(
      admin,
      "GET",
      `/api/v1/elements/${chg.key}`,
    );
    expect(det.approvals[0].steps[0].approver).toContain("CAB ristretto");
    expect(await approva(admin, chg.key)).toBe(1);

    // La correzione 1.0.1 ha ancora la critica: il gate è rosso per la vulnerabilità, e solo per quella.
    const richiesta = {
      application: "PORT",
      environment: "production",
      version: "1.0.1",
      change: chg.number as string,
    };
    await sendScan(ci, servizio, "1.0.1", [critica], 0.05);
    const rosso = await askGate(ci, richiesta);
    expect(rosso.status).toBe(409);
    expect(motivo(rosso, "vulnerabilities", /critica o alta/).status).toBe("fail");
    expect(motivo(rosso, "change_approved").status).toBe("pass");
    expect(motivo(rosso, "window").status).toBe("pass"); // l'emergenza autorizzata non aspetta la serata

    // La vulnerabilità si vede nell'elenco, con la sua scadenza.
    await login(page, "admin", slug);
    await page.goto(`/devsecops/vulnerabilities?q=${critica.id}`);
    await expect(page.getByText(critica.id).first()).toBeVisible();

    // Il business firma la nuova versione e la pipeline ricostruisce 1.0.1 con la libreria corretta: il gate passa.
    const luca$ = await apiAs(playwright, baseURL!, "richiedente", slug);
    await uatSigned(admin, luca$.req, {
      applicazione: appPortal,
      versione: "1.0.1",
      progetto: progetto.key,
      spazio: "WEB",
    });
    await luca$.req.dispose();
    await sendScan(
      ci,
      servizio,
      "1.0.1",
      [{ id: "CVE-2026-20002", severity: "low", package: "libesempio", version: "1.0" }],
      0.01,
    );
    const verde = await askGate(ci, richiesta);
    expect(verde.status, JSON.stringify(verde.reasons)).toBe(200);
    expect(verde.result).toBe("pass");

    // Il rilascio d'emergenza: la versione 1.0.1 va in produzione e il change entra in osservazione.
    await declareRelease(ci, servizio, "1.0.1", "production", { change: chg.number });
    await expect
      .poll(async () => (await call(admin, "GET", `/api/v1/elements/${chg.key}`)).element.state)
      .toBe("In osservazione");
    await ci.dispose();

    // Revisione a posteriori: nella seduta ordinaria dopo l'emergenza il CAB rivede il change deciso dal comitato ristretto.
    const organi = await call<{ items: { id: string; kind: string }[] }>(admin, "GET", "/api/v1/governance/bodies");
    const cab = organi.items.find((o) => o.kind === "cab")!;
    const seduta = await call<{ id: string }>(admin, "POST", "/api/v1/governance/meetings", {
      body_id: cab.id,
      title: uniq("CAB dopo l'emergenza"),
      scheduled_at: new Date(Date.now() + 12 * 86_400_000).toISOString(),
    });
    await call(admin, "POST", `/api/v1/governance/meetings/${seduta.id}/items`, {
      element: chg.key,
      purpose: "retrospective_review",
    });
    await page.goto(`/governance/meetings/${seduta.id}`);
    await expect(page.getByTestId("scopo-retrospective_review")).toContainText("Revisioni a posteriori");
    await expect(page.locator("ol").getByText(chg.title as string)).toBeVisible();
    await expectNoHorizontalScroll(page);
  });

  // Dal brief del modello: una vulnerabilità media, che il minimo di gruppo tollera, blocca il gate (regola locale più severa).
  test("percorso 3: una vulnerabilità media blocca il gate", async ({ playwright, baseURL }) => {
    const ci = await tokenPipeline(admin, playwright, baseURL!);
    const servizio = { name: "portale-clienti", repository: "esempio/portale-clienti", application: "PORT" };
    await sendScan(
      ci,
      servizio,
      "1.0.2",
      [{ id: "CVE-2026-20003", severity: "medium", package: "libformati", version: "4.1", fixed_in: "4.2" }],
      0.005,
    );
    const media = await askGate(ci, { application: "PORT", environment: "production", version: "1.0.2" });
    expect(media.status).toBe(409);
    expect(motivo(media, "vulnerabilities", /media/).status).toBe("fail");
    await ci.dispose();
  });

  test("gate di produzione: la regola dell'UAT dice a schermo che non vale per le emergenze né per i change standard", async ({
    page,
  }) => {
    await login(page, "admin", slug);
    await page.goto("/settings/gate");
    await page.getByRole("tab", { name: /^produ/i }).click();
    // Le regole sono righe compatte: si apre quella che si vuole leggere.
    await page.getByTestId("gate-regola-apri-acceptance").click();
    await page.getByTestId("gate-regola-apri-security_test").click();
    await expect(page.getByRole("textbox", { name: "UAT firmato: vale solo quando" })).toHaveValue(
      "-classe_change: Emergenza, Standard",
    );
    await expect(page.getByRole("textbox", { name: "Test di sicurezza: vale solo quando" })).toHaveValue(
      'tipo_intervento: "Prodotto nuovo", "Cambio maggiore"',
    );
    await expectNoHorizontalScroll(page);
  });

  test("a 375 px: le pagine dei tre percorsi senza scorrimento orizzontale e con axe pulito", async ({ page }) => {
    test.skip(!normalChange || !correttivo, "servono i percorsi precedenti");
    await page.setViewportSize({ width: 375, height: 800 });
    await login(page, "admin", slug);
    const pagine: [string, string][] = [
      [`/e/${progetto.key}?tab=documents`, "piano-documentale"],
      [`/e/${progetto.key}?tab=plan`, ""],
      [`/e/${correttivo.key}?tab=documents`, "piano-documentale"],
      [`/e/${normalChange}`, "change-section"],
      ["/governance/meetings", ""],
    ];
    for (const [url, atteso] of pagine) {
      await page.goto(url);
      if (atteso) await expect(page.getByTestId(atteso)).toBeVisible();
      else await expect(page.getByRole("heading").first()).toBeVisible();
      await networkStalled(page);
      await expectNoHorizontalScroll(page);
      expect(await axeSevere(page), url).toEqual([]);
    }
  });
});
