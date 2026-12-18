// Capitolo 6, seconda parte: Irene Fabbri (release manager) legge «Rilasci e certificazioni», pianifica
// «App mobile 3.2.0», vede gli elementi contenuti e genera la certificazione; poi le metriche di consegna e
// chi segue la politica delle pipeline.
import { expect, type Locator } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import { call } from "../../e2e/fixtures";

const F: Film = {
  id: "06b-rilasci",
  chapter: 6,
  title: {
    en: "Releases: planning, certification and metrics",
    it: "Rilasci: pianificazione, certificazione e metriche",
  },
  intro: {
    en: "The security issue is handled. Now Irene Fabbri plans the release of the mobile app 3.2.0 and checks how the pipelines behave.",
    it: "La questione di sicurezza è gestita. Ora Irene Fabbri pianifica il rilascio dell'app mobile 3.2.0 e controlla come si comportano le pipeline.",
  },
  points: {
    en: [
      "What is going out, and what is missing",
      "Plan the release and see what it contains",
      "Generate the change certification",
      "Delivery metrics, and who follows the pipeline policy",
    ],
    it: [
      "Che cosa esce, e che cosa manca",
      "Pianificare il rilascio e vedere che cosa contiene",
      "Generare la certificazione del change",
      "Le metriche di consegna, e chi segue la politica delle pipeline",
    ],
  },
  next: { en: "Next: tests.", it: "Poi: i test." },
};

film(F, async (s) => {
  const t = (en: string, it: string) => s.t(en, it);
  const page = s.page;
  page.setDefaultTimeout(15_000);
  const NAME = "3.2.0";
  const REQ = t("Instant transfers in the mobile app", "Bonifici istantanei nell'app mobile");
  const S1 = t("Confirm instant transfers with fingerprint", "Conferma con impronta dei bonifici istantanei");
  const S2 = t("Receipt of instant transfers in the app", "Ricevuta dei bonifici istantanei nell'app");

  // --- Dati, fuori ripresa. Si ritirano i piani di un giro precedente con lo stesso nome.
  await s.login("rilasci", "/");
  const rel = page.request;
  const plans = await call<{ items: { id: string; version: string; status: string; kind: string }[] }>(
    rel,
    "GET",
    "/api/v1/devsecops/releases",
  );
  for (const p of plans.items.filter((x) => x.version === NAME && x.kind === "plan")) {
    await call(rel, "POST", `/api/v1/devsecops/release-plans/${p.id}/cancel`, { reason: "Ripresa della guida" });
  }
  await s.login("admin", "/");
  const adm = page.request;
  const units = await call<{ items: { id: string }[] }>(adm, "GET", "/api/v1/org/units");
  const { items: members } = await call<{ items: { id: string; display_name: string }[] }>(
    adm,
    "GET",
    "/api/v1/members",
  );
  const sponsor = members.find((m) => m.display_name === "Marta Ferri")!.id;
  const rq = await call<{ id: string; key: string }>(adm, "POST", "/api/v1/demand/requests", {
    title: REQ,
    description: t(
      "Customers can send an instant transfer from the mobile app.",
      "I clienti possono fare un bonifico istantaneo dall'app mobile.",
    ),
    requesting_unit_id: units.items[0]?.id,
    sponsor_id: sponsor,
    fields: { urgenza: "Media" },
  });
  const mk = async (title: string) =>
    (await call<{ key: string }>(adm, "POST", "/api/v1/work/spaces/WEB/items", { type: "story", title })).key;
  const K1 = await mk(S1);
  const K2 = await mk(S2);

  await s.login("rilasci", "/devsecops");
  await opening(s, F);

  /** Sceglie una voce da un selettore: apre, cerca, clicca la voce. */
  const choose = async (trigger: Locator, option: string | RegExp, search?: string) => {
    await s.click(trigger);
    if (search) await s.type(page.getByRole("combobox", { name: /^(Search|Cerca)/ }), search);
    await s.click(page.getByRole("option").filter({ hasText: option }).first());
  };

  /** Porta un elemento a metà schermo, così la didascalia non lo copre, e lo mette in evidenza. */
  const mostra = async (l: Locator) => {
    await l.evaluate((e) => e.scrollIntoView({ block: "center", behavior: "smooth" }));
    await s.pause(700);
    await s.spot(l);
  };

  await s.step(
    {
      en: "Irene Fabbri is the release manager. She opens Releases from the menu.",
      it: "Irene Fabbri è la release manager. Apre «Rilasci» dal menu.",
    },
    async () => {
      await s.click(page.getByRole("link", { name: t("Releases", "Rilasci"), exact: true }).first());
      await expect(page).toHaveURL(/\/rilasci$/);
      await expect(page.getByTestId("rilascio").first()).toBeVisible();
    },
  );
  await s.step(
    {
      en: "Each release has three moments: prepared, approved, installed. Next to them, what is still missing.",
      it: "Ogni rilascio ha tre momenti: preparato, approvato, installato. Accanto, che cosa manca ancora.",
    },
    async () => {
      await s.spot(page.getByTestId("rilascio").first());
    },
  );
  await s.step(
    {
      en: "Releases come from the pipelines, or a person plans them. She plans the mobile app 3.2.0.",
      it: "I rilasci arrivano dalle pipeline, o li pianifica una persona. Lei pianifica l'app mobile 3.2.0.",
    },
    async () => {
      await s.click(page.getByTestId("apri-pianifica"));
      await s.spot(page.getByTestId("pianifica-rilascio"));
    },
  );
  const form = page.getByTestId("pianifica-rilascio");
  await s.step(
    {
      en: "When several applications go out together, one release covers them all, under one change.",
      it: "Se escono insieme più applicazioni, un solo rilascio le tiene tutte, con un solo change.",
    },
    async () => {
      await s.spot(page.getByTestId("che-cosa-esce"));
    },
  );
  await s.step(
    {
      en: "A name and a planned date: the release goes live in January, after the year-end freeze.",
      it: "Un nome e una data prevista: il rilascio va in produzione a gennaio, dopo il congelamento di fine anno.",
    },
    async () => {
      await s.type(form.getByLabel(t("Name or version", "Nome o versione")), NAME);
      const when = form.getByLabel(t("Planned date", "Data prevista"));
      await s.click(when);
      await when.fill("2027-01-12");
    },
  );
  await s.step(
    {
      en: "The application, and the request that asked for the change: this links code and business need.",
      it: "L'applicazione e la richiesta che ha chiesto la modifica: così si collegano codice e bisogno di business.",
    },
    async () => {
      await choose(
        form.getByRole("combobox", { name: t("Application", "Applicazione") }),
        /App mobile clienti/,
        "App mobile",
      );
      await choose(
        form.getByRole("combobox", { name: t("Linked request", "Richiesta collegata") }),
        new RegExp(rq.key),
        REQ,
      );
    },
  );
  await s.step(
    {
      en: "Plan: the release exists, marked as planned, and its change is the key of the request.",
      it: "Pianifica: il rilascio esiste, segnato come pianificato, e il suo change è la chiave della richiesta.",
    },
    async () => {
      await s.click(form.getByTestId("conferma-pianifica"));
      await expect(page).toHaveURL(/\/rilasci\/[0-9a-f-]{36}$/);
      await s.spot(page.getByTestId("rilascio-pianificato"));
    },
  );
  await s.step(
    {
      en: "Add the first story to the plan. A commit mentioning its key is only a clue to check.",
      it: "Aggiungi la prima story al piano. Un commit che cita il codice è un indizio da verificare.",
    },
    async () => {
      await s.click(page.getByTestId("aggiungi-elementi"));
      const add = page.getByTestId("form-aggiungi-elemento");
      await s.scroll(260);
      await choose(add.getByRole("combobox", { name: t("Item", "Elemento") }), new RegExp(K1), S1);
      await s.type(
        add.getByLabel(t("Why it is part of the release", "Perché entra nel rilascio")),
        t("Agreed with the team", "Concordato con il team"),
      );
      await s.click(add.getByTestId("conferma-aggiungi"));
      await expect(page.getByTestId("voce-rilascio").first()).toBeVisible();
    },
  );
  await s.step(
    {
      en: "A second story joins the release. Each item keeps who added it, when and why.",
      it: "Una seconda storia entra nel rilascio. Ogni elemento conserva chi l'ha aggiunto, quando e perché.",
    },
    async () => {
      const add = page.getByTestId("form-aggiungi-elemento");
      if (!(await add.isVisible().catch(() => false))) await s.click(page.getByTestId("aggiungi-elementi"));
      await s.scroll(260);
      await choose(add.getByRole("combobox", { name: t("Item", "Elemento") }), new RegExp(K2), S2);
      const why = add.getByLabel(t("Why it is part of the release", "Perché entra nel rilascio"));
      await why.fill("");
      await s.type(why, t("Agreed with the team", "Concordato con il team"));
      await s.click(add.getByTestId("conferma-aggiungi"));
      await expect(page.getByTestId("voce-rilascio")).toHaveCount(2);
      await s.spot(page.getByTestId("elementi-rilascio"));
    },
  );
  await s.step(
    {
      en: "Compare planned items with work progress. Verify inclusion when the package arrives.",
      it: "Confronta il contenuto previsto con l’avanzamento. Verifica l’inclusione quando arriva il pacchetto.",
    },
    async () => {
      await mostra(page.getByText(t("Planned items", "Contenuto previsto"), { exact: true }).first().locator("../.."));
    },
  );
  await s.step(
    {
      en: "The release notes are built from the items: what goes out, in words a customer-facing team can read.",
      it: "Le note di rilascio si costruiscono dagli elementi: che cosa esce, in parole leggibili da chi parla coi clienti.",
    },
    async () => {
      const note = page.getByTestId("note-rilascio");
      await note.scrollIntoViewIfNeeded();
      await s.scroll(300);
      await s.spot(page.getByTestId("note-markdown").first());
    },
  );
  await s.step(
    {
      en: "The change certification gathers items, tests and checks into one document for the approver.",
      it: "La certificazione del change raccoglie elementi, test e controlli in un solo documento per chi approva.",
    },
    async () => {
      await s.click(page.getByTestId("link-certificazione"));
      await expect(page).toHaveURL(/certificazione/);
    },
  );
  await s.step(
    {
      en: "Generate certification: the version is kept as it is, with its fingerprint, and shows what is missing.",
      it: "Genera la certificazione: la versione resta così com'è, con la sua impronta, e mostra ciò che manca.",
    },
    async () => {
      const main = page.locator("#contenuto");
      await s.click(
        main.getByRole("button", { name: t("Generate certification", "Genera la certificazione"), exact: true }),
      );
      const confirm = page.getByTestId("conferma-certificazione");
      if (await confirm.isVisible().catch(() => false))
        await s.click(confirm.getByRole("button", { name: t("Generate anyway", "Genera lo stesso"), exact: true }));
      await expect(main.getByText(/Irene Fabbri/).first()).toBeVisible();
    },
  );

  await s.step(
    {
      en: "Under Planning, find the version and compare it with the agreed scope.",
      it: "In Pianificazione cerca la versione e confrontala con il perimetro concordato.",
    },
    async () => {
      await page.goto("/rilasci");
      await s.click(page.getByRole("button", { name: t("Planning", "Pianificazione"), exact: true }));
      await s.type(
        page.getByRole("searchbox", {
          name: t("Search version, name or application", "Cerca versione, nome o applicazione"),
        }),
        NAME,
      );
      await mostra(page.getByRole("article").filter({ hasText: NAME }).first());
      await s.photo();
    },
  );
  await s.step(
    {
      en: "Open UAT for the reported component. Check its change and version before using the results.",
      it: "Apri la verifica UAT del componente dichiarato. Confronta change e versione prima di usare gli esiti.",
    },
    async () => {
      await page.goto("/rilasci");
      await s.click(page.locator('a[href*="/test/cicli?"][href*="versione="]').first());
      await s.spot(page.getByTestId("release-test-scope"));
    },
  );
  await s.step(
    {
      en: "From there, the delivery metrics: how often you release, how fast, how many go wrong.",
      it: "Da lì si aprono le metriche di consegna: ogni quanto si rilascia, in quanto tempo, quanti vanno male.",
    },
    async () => {
      await page.goto("/rilasci");
      await s.click(
        page
          .getByTestId("pannello-rilasci")
          .getByRole("link", { name: t("Delivery metrics", "Metriche di consegna"), exact: true }),
      );
      await expect(page).toHaveURL(/metriche/);
      await s.settle();
      await mostra(page.getByTestId("metrica-spiegazione").first());
    },
  );
  await s.step(
    {
      en: "In Configuration, the pipeline policy says which checks are required, and who really runs them.",
      it: "In Configurazione, la politica della pipeline dice quali controlli servono e chi li esegue davvero.",
    },
    async () => {
      await page.goto("/configurazione/devsecops/politica?tab=aderenza");
      await s.settle();
      const head = page.getByText(/^(Which checks are missing|Quali controlli mancano)$/i).first();
      const sec = head.locator("xpath=ancestor::section[1]");
      await s.spot((await sec.count()) ? sec : head);
    },
  );
  await s.step(
    {
      en: "Gate rules, release settings and the DevSecOps policy are this organisation's own: you change them in Configuration.",
      it: "Regole del gate, impostazioni dei rilasci e politica DevSecOps sono quelle di questa organizzazione: si cambiano in Configurazione.",
    },
    async () => {
      await page.goto("/configurazione/gate");
      await s.settle();
      await s.spot(page.getByRole("heading", { level: 1 }));
    },
  );
});
