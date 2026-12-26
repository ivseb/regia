import { expect, type Locator } from "@playwright/test";
import { film, opening, type Film } from "../study";
import { call } from "../../e2e/fixtures";

const F: Film = {
  id: "09-architecture",
  chapter: 9,
  title: {
    en: "Architecture: catalogue, dependencies and diagrams",
    it: "Architettura: catalogo, dipendenze e diagrammi",
  },
  intro: {
    en: "Before touching payments, the architect asks: if the instant payments gateway stops, who is affected?",
    it: "Prima di toccare i pagamenti, l'architetto si chiede: se il gateway dei bonifici istantanei si ferma, chi ne risente?",
  },
  points: {
    en: [
      "Register the new application in the catalogue",
      "Declare what depends on what",
      "Run an impact analysis on the map",
      "Compare a variant with the C4 diagram",
    ],
    it: [
      "Registrare la nuova applicazione nel catalogo",
      "Dichiarare chi dipende da chi",
      "Fare l'analisi d'impatto sulla mappa",
      "Confrontare una variante con il C4",
    ],
  },
  next: { en: "Next: documents and knowledge.", it: "Poi: documenti e conoscenza." },
};

const CODE = "GW-BIST";

film(F, async (s) => {
  const t = (en: string, it: string) => s.t(en, it);
  const NAME = t("Instant payments gateway", "Gateway bonifici istantanei");
  const page = s.page;
  page.setDefaultTimeout(12_000);

  // Dati: fuori ripresa. Si toglie il gateway di un giro precedente (con le sue dipendenze) per ripartire puliti.
  await s.login("arch", "/architecture");
  const apps = await call<{ items: { id: string; key: string; code: string }[] }>(
    page.request,
    "GET",
    "/api/v1/architecture/applications",
  );
  for (const a of apps.items.filter((x) => x.code === CODE)) {
    const dgs = await call<{ items: { id: string; name: string }[] }>(
      page.request,
      "GET",
      "/api/v1/architecture/diagrams",
    );
    for (const d of dgs.items.filter((x) => /Gateway bonifici istantanei|Instant payments gateway/.test(x.name)))
      await page.request.delete(`/api/v1/architecture/diagrams/${d.id}`);
    const rels = await call<{ items: { id: string }[] }>(
      page.request,
      "GET",
      `/api/v1/architecture/relations?element=${a.key}`,
    );
    for (const r of rels.items) await call(page.request, "DELETE", `/api/v1/architecture/relations/${r.id}`);
    // Un'applicazione eliminata tiene il suo codice: si libera prima, così il giro dopo può riusarlo.
    await call(page.request, "PATCH", `/api/v1/architecture/applications/${a.id}`, {
      code: `OLD-${Date.now().toString(36)}`,
    });
    await call(page.request, "DELETE", `/api/v1/elements/${a.key}`);
  }
  await page.goto("/architecture?tab=applications");
  await s.settle();

  const tabs = page.getByTestId("area-schede");
  const goTab = (en: string, it: string) => s.click(tabs.getByRole("tab", { name: t(en, it), exact: true }));
  /** Le pagine che servono di rado stanno in «Altre viste». */
  const goView = async (view: string) => {
    await s.click(page.getByTestId("area-altro").locator("summary"));
    await s.click(page.getByTestId(`area-${view}`));
  };
  /** Sceglie una voce da un selettore dell'interfaccia, come una persona: apre, (cerca), clicca la voce. */
  const choose = async (trigger: Locator, option: string | RegExp, search?: string) => {
    await s.click(trigger);
    if (search) await s.type(page.getByRole("combobox", { name: /^(Search|Cerca)/ }), search);
    await s.click(page.getByRole("option", { name: option }).first());
  };

  await opening(s, F);

  await s.step(
    {
      en: "Elena Conti, the architect, must answer one question before the payments work starts.",
      it: "Elena Conti, l'architetto, deve rispondere a una domanda prima che parta il lavoro sui pagamenti.",
    },
    async () => {
      await s.spot(tabs);
    },
  );
  await s.step(
    {
      en: "The catalogue lists every application. The new instant payments gateway is not here yet.",
      it: "Il catalogo elenca ogni applicazione. Il nuovo gateway dei bonifici istantanei non c'è ancora.",
    },
    async () => {
      await s.spot(page.getByRole("table"));
    },
  );

  await s.step(
    {
      en: "Check the business capability and its supporting applications before assessing the impact.",
      it: "Controlla la capability e le applicazioni che la supportano prima di stimare l’impatto.",
    },
    async () => {
      await goView("capability");
      const matrix = page.getByText(
        t("Ownership and direct coverage matrix", "Matrice delle responsabilità e della copertura diretta"),
        { exact: true },
      );
      await s.click(matrix);
      await s.spot(matrix);
    },
  );
  await s.step(
    {
      en: "Check missing owners and dependencies with the team before assigning work.",
      it: "Prima di assegnare il lavoro, verifica con il team i referenti e le dipendenze mancanti.",
    },
    async () => {
      await goTab("Applications", "Applicazioni");
      const label = t("Check catalog data", "Controlla i dati del catalogo");
      await s.click(page.getByRole("button", { name: label }));
      await s.spot(page.getByRole("combobox", { name: label }));
      await s.click(page.getByRole("button", { name: label }));
    },
  );
  await s.step(
    {
      en: "A logical asset groups applications. Check that the catalogue reflects the actual services.",
      it: "Un asset logico raggruppa applicazioni. Verifica che il catalogo rispecchi i servizi effettivi.",
    },
    async () => {
      await goTab("Logical assets", "Asset logici");
      await s.spot(page.getByRole("heading", { level: 1 }));
      await goTab("Applications", "Applicazioni");
    },
  );

  // 1. Il catalogo
  await s.step({ en: "She registers it: New application.", it: "Lo registra: Nuova applicazione." }, async () => {
    await s.click(page.getByRole("button", { name: t("New application", "Nuova applicazione"), exact: true }));
  });
  await s.step(
    {
      en: "A name and a short code that everyone will recognise.",
      it: "Un nome e un codice breve che tutti riconoscano.",
    },
    async () => {
      await s.type(page.getByLabel(t("Name", "Nome"), { exact: true }), NAME);
      await s.type(page.getByLabel(t("Code", "Codice"), { exact: true }), CODE);
    },
  );
  await s.step(
    {
      en: "It moves customer money, so it is critical and supports a critical function.",
      it: "Muove i soldi dei clienti: è critica e sostiene una funzione critica.",
    },
    async () => {
      await choose(
        page.getByRole("combobox", { name: t("Criticality", "Criticità"), exact: true }),
        t("critical", "critica"),
      );
      const crit = page.getByRole("checkbox", { name: /^(Critical function|Funzione critica)/ });
      await s.click(crit);
      await expect(crit).toBeChecked();
    },
  );
  await s.step(
    {
      en: "Create: the gateway is now in the catalogue, with its own key.",
      it: "Crea: il gateway entra nel catalogo, con la sua chiave.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: t("Create", "Crea"), exact: true }));
      await s.spot(page.getByRole("row").filter({ hasText: CODE }));
    },
  );

  // 2. Le dipendenze
  await s.step(
    { en: "Next, who depends on whom. Open Dependencies.", it: "Ora, chi dipende da chi. Apre Dipendenze." },
    async () => {
      await goView("dependencies");
    },
  );
  const newDep = async (source: string | RegExp, rel: string, target: string | RegExp) => {
    const open = page.getByRole("button", { name: t("New dependency", "Nuova dipendenza"), exact: true });
    await s.click(open);
    const form = page
      .locator("form")
      .filter({ has: page.getByRole("button", { name: t("Add", "Aggiungi"), exact: true }) });
    await choose(form.getByRole("combobox", { name: t("Source", "Origine"), exact: true }), source);
    await choose(form.getByRole("combobox", { name: t("Relation", "Relazione"), exact: true }), rel);
    await choose(form.getByRole("combobox", { name: t("Target", "Destinazione"), exact: true }), target);
    await s.click(form.getByRole("button", { name: t("Add", "Aggiungi"), exact: true }));
    await form.waitFor({ state: "hidden" });
  };
  await s.step(
    {
      en: "The customer mobile app calls the gateway's APIs: that is the first link.",
      it: "L'app mobile dei clienti chiama le API del gateway: è il primo legame.",
    },
    async () => {
      await newDep(/App mobile clienti/, "chiama le API di", new RegExp(NAME));
    },
  );
  await s.step(
    {
      en: "And the gateway depends on the payments module to move the money.",
      it: "E il gateway dipende dal modulo pagamenti per muovere i soldi.",
    },
    async () => {
      await newDep(new RegExp(NAME), "dipende da", /Modulo pagamenti/);
      await s.spot(page.getByRole("row").filter({ hasText: NAME }).first());
    },
  );

  // 3. La mappa e l'impatto
  await s.step({ en: "Open the Map and look for the gateway.", it: "Apre la Mappa e cerca il gateway." }, async () => {
    await goTab("Map", "Mappa");
    await s.click(page.getByTestId("map-more").locator("summary"));
    await s.click(
      page.getByText(t("Full network, with capabilities and suppliers", "Rete completa, con capability e fornitori")),
    );
    await s.type(page.getByLabel(t("Find", "Trova"), { exact: true }), NAME);
    await s.press("Enter");
  });
  await s.step(
    {
      en: "Impact analysis: the mobile app, and everything behind it, would feel a stop of the gateway.",
      it: "Analisi d'impatto: un fermo del gateway lo sentirebbero l'app mobile e tutto ciò che sta dietro.",
    },
    async () => {
      await s.spot(
        page.getByRole("heading", {
          name: new RegExp(t("What depends on this item", "Cosa dipende da questo elemento"), "i"),
        }),
      );
    },
  );
  await s.step(
    {
      en: "The other way round: what the gateway itself needs to work.",
      it: "Dall'altra parte: ciò che serve al gateway per funzionare.",
    },
    async () => {
      await s.spot(page.getByRole("heading", { name: new RegExp(t("What it depends on", "Da cosa dipende"), "i") }));
    },
  );

  // 4. Il diagramma C4
  await s.step(
    {
      en: "To show the team, she generates a diagram. Open Diagrams.",
      it: "Per mostrarlo al team genera un diagramma. Apre Diagrammi.",
    },
    async () => {
      await goView("diagrams");
    },
  );
  await s.step(
    {
      en: "Pick the gateway and the Container level: its services and databases.",
      it: "Sceglie il gateway e il livello Container: servizi e database dell'applicazione.",
    },
    async () => {
      await choose(
        page.getByRole("combobox", { name: t("Application or asset", "Applicazione o asset"), exact: true }),
        new RegExp(NAME),
        NAME,
      );
      await s.click(page.getByRole("radio", { name: /Container/ }));
    },
  );
  await s.step(
    {
      en: "Generate the diagram: Regia works it out from the catalogue.",
      it: "Genera il diagramma: Regia lo ricava dal catalogo.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: t("Generate the diagram", "Genera il diagramma"), exact: true }));
      await expect(page.getByRole("img", { name: /C4/ })).toBeVisible();
    },
  );
  const fonti = page.getByTestId("c4-fonti");
  await s.step(
    {
      en: "This box says where the boxes come from, and what the catalogue still lacks: no database.",
      it: "Questo riquadro dice da dove vengono i riquadri e che cosa manca ancora nel catalogo: nessun database.",
    },
    async () => {
      const sommario = fonti.locator("summary");
      if (!(await fonti.evaluate((el) => (el as HTMLDetailsElement).open))) await s.click(sommario);
      await s.spot(fonti);
    },
  );
  const add = page.locator("#c4-aggiungi");
  await s.step(
    {
      en: "From the diagram she adds a linked system: the gateway signs customers in through IAM.",
      it: "Dal diagramma aggiunge un sistema collegato: il gateway fa entrare i clienti tramite IAM.",
    },
    async () => {
      await s.click(
        add.getByRole("button", { name: t("Add a linked system", "Aggiungi un sistema collegato"), exact: true }),
      );
      const form = add.getByRole("form", { name: t("Add a linked system", "Aggiungi un sistema collegato") });
      await choose(
        form.getByRole("combobox", { name: t("The other system", "L'altro sistema"), exact: true }),
        /IAM/,
        "IAM",
      );
      await s.type(form.getByLabel(t("Protocol (optional)", "Protocollo (facoltativo)")), "OIDC");
      await s.click(form.getByRole("button", { name: t("Add the dependency", "Aggiungi la dipendenza"), exact: true }));
      await expect(
        form.getByText(
          t(
            "Dependency added: the diagram has been recalculated.",
            "Dipendenza aggiunta: il diagramma è stato ricalcolato.",
          ),
        ),
      ).toBeVisible();
    },
  );
  await s.step(
    {
      en: "And a database, picked from the technology catalogue. The diagram recalculates.",
      it: "E un database, scelto dal catalogo delle tecnologie. Il diagramma si ricalcola.",
    },
    async () => {
      await s.click(
        add.getByRole("button", {
          name: t("Add a database or a technology", "Aggiungi un database o una tecnologia"),
          exact: true,
        }),
      );
      const form = add.getByRole("form", {
        name: t("Add a database or a technology", "Aggiungi un database o una tecnologia"),
      });
      await choose(form.getByRole("combobox", { name: t("Technology", "Tecnologia"), exact: true }), /PostgreSQL/);
      await s.click(
        form.getByRole("button", { name: t("Add to the application", "Aggiungi all'applicazione"), exact: true }),
      );
      await expect(
        form.getByText(
          t(
            "Technology added: the diagram has been recalculated.",
            "Tecnologia aggiunta: il diagramma è stato ricalcolato.",
          ),
        ),
      ).toBeVisible();
    },
  );
  await s.step(
    {
      en: "Now the diagram shows the gateway, IAM, the payments module and its database: the answer for the team.",
      it: "Ora il diagramma mostra gateway, IAM, modulo pagamenti e database: la risposta per il team.",
    },
    async () => {
      await s.spot(page.getByRole("img", { name: /C4/ }));
      await s.photo();
    },
  );
  const modes = page.getByRole("group", { name: t("Origin and comparison", "Origine e confronto") });
  await s.step(
    {
      en: "To explore a different solution, copy the C4 systems into a variant.",
      it: "Per valutare una soluzione diversa copia i sistemi del C4 in una variante.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: t("Design a variant", "Progetta una variante"), exact: true }));
      await s.click(modes.getByRole("button", { name: t("Design", "Progetta"), exact: true }));
    },
  );
  await s.step(
    {
      en: "Add a proposed shape. Saving the drawing leaves the shared catalog unchanged.",
      it: "Aggiungi una proposta. Il salvataggio del disegno lascia invariato il catalogo condiviso.",
    },
    async () => {
      await s.type(
        page.getByRole("textbox", { name: t("Proposed name", "Nome della proposta") }),
        t("Payment alerts", "Avvisi bonifici"),
      );
      await s.click(page.getByRole("button", { name: t("Insert shape", "Inserisci forma"), exact: true }));
      await s.click(page.getByRole("button", { name: t("Save", "Salva"), exact: true }));
      await expect(page.getByRole("button", { name: t("Saved", "Salvato"), exact: true })).toBeVisible();
    },
  );
  await s.step(
    {
      en: "Compare the proposal with the catalog. Check the differences before registering any change.",
      it: "Confronta la proposta con il catalogo. Verifica le differenze prima di registrare una modifica.",
    },
    async () => {
      await s.click(modes.getByRole("button", { name: t("Compare", "Confronta"), exact: true }));
      const proposal = page.getByRole("button", { name: /Payment alerts|Avvisi bonifici/ });
      await proposal.evaluate((e) => e.scrollIntoView({ block: "center" }));
      await s.spot(proposal);
      await s.photo("-variant");
    },
  );
  await s.step(
    {
      en: "Relation types, technologies and thresholds are this organisation's own: you change them in Settings.",
      it: "Tipi di relazione, tecnologie e soglie sono quelli di questa organizzazione: si cambiano in Impostazioni.",
    },
    async () => {
      await goView("settings");
      await s.spot(page.getByRole("heading", { name: t("Relation types", "Tipi di relazione") }));
    },
  );
});
