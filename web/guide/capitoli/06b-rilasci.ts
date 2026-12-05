// Capitolo 6, seconda parte: Irene Fabbri (release manager) pianifica «App mobile 3.2.0», vede gli
// elementi contenuti e la certificazione; poi l'aderenza delle pipeline e le metriche di consegna.
import { expect, type Locator } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import { call } from "../../e2e/fixtures";

const F: Film = {
  id: "06b-rilasci",
  chapter: 6,
  title: { en: "Releases: planning, certification, adherence and metrics", it: "Rilasci: pianificazione, certificazione, aderenza e metriche" },
  intro: {
    en: "The security issue is handled. Now Irene Fabbri plans the release of the mobile app 3.2.0 and checks how the pipelines behave.",
    it: "La questione di sicurezza è gestita. Ora Irene Fabbri pianifica il rilascio dell'app mobile 3.2.0 e controlla come si comportano le pipeline.",
  },
  points: {
    en: ["Plan the release and see what it contains", "Generate the change certification", "Pipeline adherence", "Delivery metrics"],
    it: ["Pianificare il rilascio e vedere che cosa contiene", "Generare la certificazione del change", "Aderenza delle pipeline", "Metriche di consegna"],
  },
  next: { en: "Next: tests.", it: "Poi: i test." },
};

film(F, async (s) => {
  const t = (en: string, it: string) => s.t(en, it);
  const page = s.page;
  page.setDefaultTimeout(15_000);
  const NAME = "App mobile 3.2.0";
  const REQ = t("Instant transfers in the mobile app", "Bonifici istantanei nell'app mobile");
  const S1 = t("Confirm instant transfers with fingerprint", "Conferma con impronta dei bonifici istantanei");
  const S2 = t("Receipt of instant transfers in the app", "Ricevuta dei bonifici istantanei nell'app");

  // --- Dati, fuori ripresa. Si ritirano i piani di un giro precedente con lo stesso nome.
  await s.login("rilasci", "/");
  const rel = page.request;
  const plans = await call<{ items: { id: string; version: string; status: string; kind: string }[] }>(rel, "GET", "/api/v1/devsecops/releases");
  for (const p of plans.items.filter((x) => x.version === NAME && x.kind === "plan")) {
    await call(rel, "POST", `/api/v1/devsecops/release-plans/${p.id}/cancel`, { reason: "Ripresa della guida" });
  }
  await s.login("admin", "/");
  const adm = page.request;
  const units = await call<{ items: { id: string }[] }>(adm, "GET", "/api/v1/org/units");
  const { items: members } = await call<{ items: { id: string; display_name: string }[] }>(adm, "GET", "/api/v1/members");
  const sponsor = members.find((m) => m.display_name === "Marta Ferri")!.id;
  const rq = await call<{ id: string; key: string }>(adm, "POST", "/api/v1/demand/requests", {
    title: REQ, description: t("Customers can send an instant transfer from the mobile app.", "I clienti possono fare un bonifico istantaneo dall'app mobile."), requesting_unit_id: units.items[0]?.id, sponsor_id: sponsor, fields: { urgenza: "Media" },
  });
  const mk = async (title: string) => (await call<{ key: string }>(adm, "POST", "/api/v1/work/spaces/WEB/items", { type: "story", title })).key;
  const K1 = await mk(S1);
  const K2 = await mk(S2);

  await s.login("rilasci", "/devsecops");
  await opening(s, F);

  /** Sceglie una voce da un selettore: apre, cerca, clicca la voce. */
  const choose = async (trigger: Locator, option: string | RegExp, search?: string) => {
    await s.click(trigger);
    if (search) await s.type(page.getByRole("combobox", { name: /^(Search|Cerca)/ }), search);
    await s.click(page.getByRole("option", { name: option }).first());
  };

  await s.step({ en: "Irene Fabbri is the release manager. From DevSecOps she opens Releases.", it: "Irene Fabbri è la release manager. Da DevSecOps apre Rilasci." }, async () => {
    await s.click(page.getByTestId("vai-rilasci").getByRole("link", { name: t("Releases", "Rilasci"), exact: true }));
    await expect(page).toHaveURL(/\/rilasci$/);
  });
  await s.step({ en: "Releases arrive from pipelines, or are planned here by hand. She plans the mobile app 3.2.0.", it: "I rilasci arrivano dalle pipeline, o si pianificano qui a mano. Pianifica l'app mobile 3.2.0." }, async () => {
    await s.click(page.getByTestId("apri-pianifica"));
    await s.spot(page.getByTestId("pianifica-rilascio"));
  });
  const form = page.getByTestId("pianifica-rilascio");
  await s.step({ en: "A name and a planned date: the release goes live in January, after the year-end freeze.", it: "Un nome e una data prevista: il rilascio va in produzione a gennaio, dopo il congelamento di fine anno." }, async () => {
    await s.type(form.getByLabel(t("Name or version", "Nome o versione")), NAME);
    const when = form.getByLabel(t("Planned date", "Data prevista"));
    await s.click(when);
    await when.fill("2027-01-12");
  });
  await s.step({ en: "The application, and the request that asked for the change: this links code and business need.", it: "L'applicazione e la richiesta che ha chiesto la modifica: così si collegano codice e bisogno di business." }, async () => {
    await choose(form.getByRole("combobox", { name: t("Application", "Applicazione") }), /APP-MOB/, "App mobile");
    await choose(form.getByRole("combobox", { name: t("Linked request", "Richiesta collegata") }), new RegExp(rq.key), REQ);
  });
  await s.step({ en: "Plan: the release exists, marked as planned, and its change is the key of the request.", it: "Pianifica: il rilascio esiste, segnato come pianificato, e il suo change è la chiave della richiesta." }, async () => {
    await s.click(form.getByTestId("conferma-pianifica"));
    await expect(page).toHaveURL(/\/rilasci\/[0-9a-f-]{36}$/);
    await s.spot(page.getByTestId("rilascio-pianificato"));
  });
  await s.step({ en: "Commits that mention an item's key add it by themselves. For the rest, she adds items by hand, with the reason.", it: "I commit che citano la chiave di un elemento lo aggiungono da soli. Per il resto, aggiunge elementi a mano, col motivo." }, async () => {
    await s.click(page.getByTestId("aggiungi-elementi"));
    const add = page.getByTestId("form-aggiungi-elemento");
    await s.scroll(260);
    await choose(add.getByRole("combobox", { name: t("Item", "Elemento") }), new RegExp(K1), S1);
    await s.type(add.getByLabel(t("Why it is part of the release", "Perché entra nel rilascio")), t("The commit did not mention the key", "Il commit non citava la chiave"));
    await s.click(add.getByTestId("conferma-aggiungi"));
    await expect(page.getByTestId("voce-rilascio").first()).toBeVisible();
  });
  await s.step({ en: "A second story joins the release. Each item keeps who added it, when and why.", it: "Una seconda storia entra nel rilascio. Ogni elemento conserva chi l'ha aggiunto, quando e perché." }, async () => {
    const add = page.getByTestId("form-aggiungi-elemento");
    if (!(await add.isVisible().catch(() => false))) await s.click(page.getByTestId("aggiungi-elementi"));
    await s.scroll(260);
    await choose(add.getByRole("combobox", { name: t("Item", "Elemento") }), new RegExp(K2), S2);
    const why = add.getByLabel(t("Why it is part of the release", "Perché entra nel rilascio"));
    await why.fill("");
    await s.type(why, t("The commit did not mention the key", "Il commit non citava la chiave"));
    await s.click(add.getByTestId("conferma-aggiungi"));
    await expect(page.getByTestId("voce-rilascio")).toHaveCount(2);
    await s.spot(page.getByTestId("elementi-rilascio"));
  });
  await s.step({ en: "The release notes are built from the items: what goes out, in words a customer-facing team can read.", it: "Le note di rilascio si costruiscono dagli elementi: che cosa esce, in parole leggibili da chi parla coi clienti." }, async () => {
    const note = page.getByTestId("note-rilascio");
    await note.scrollIntoViewIfNeeded();
    await s.scroll(300);
    await s.spot(page.getByTestId("note-markdown").first());
  });
  await s.step({ en: "The change certification gathers items, tests and checks into one document for the approver.", it: "La certificazione del change raccoglie elementi, test e controlli in un solo documento per chi approva." }, async () => {
    await s.click(page.getByTestId("link-certificazione"));
    await expect(page).toHaveURL(/certificazione/);
  });
  await s.step({ en: "Generate certification: the version is kept as it is, with its fingerprint, and shows what is missing.", it: "Genera la certificazione: la versione resta così com'è, con la sua impronta, e mostra ciò che manca." }, async () => {
    const main = page.locator("#contenuto");
    await s.click(main.getByRole("button", { name: t("Generate certification", "Genera la certificazione"), exact: true }));
    const confirm = page.getByTestId("conferma-certificazione");
    if (await confirm.isVisible().catch(() => false)) await s.click(confirm.getByRole("button", { name: t("Generate anyway", "Genera lo stesso"), exact: true }));
    await expect(main.getByText(/Irene Fabbri/).first()).toBeVisible();
  });

  await s.step({ en: "Pipeline adherence: which controls every pipeline must run, and who really runs them.", it: "Aderenza delle pipeline: quali controlli deve eseguire ogni pipeline, e chi li esegue davvero." }, async () => {
    await page.goto("/devsecops/aderenza");
    await s.settle();
  });
  await s.step({ en: "At the top the counts by application and service; below, which kind of control is missing most.", it: "In alto i conteggi per applicazione e per servizio; sotto, quale tipo di controllo manca di più." }, async () => {
    const head = page.getByText(/^(Which checks are missing|Quali controlli mancano)$/i).first();
    const sec = head.locator("xpath=ancestor::section[1]");
    await s.spot((await sec.count()) ? sec : head);
  });
  await s.step({ en: "Delivery metrics: the four DORA measures, computed from releases, checks and incidents already in Regia.", it: "Metriche di consegna: le quattro misure DORA, calcolate da rilasci, controlli e incidenti già in Regia." }, async () => {
    await page.goto("/devsecops/metriche");
    await s.settle();
    await s.scroll(180);
    await s.spot(page.getByTestId("metrica-spiegazione").first());
  });
  await s.step({ en: "Gate rules, release settings and the DevSecOps policy are this organisation's own: you change them in Configuration.", it: "Regole del gate, impostazioni dei rilasci e politica DevSecOps sono quelle di questa organizzazione: si cambiano in Configurazione." }, async () => {
    await page.goto("/configurazione/gate");
    await s.settle();
    await s.spot(page.getByRole("heading", { level: 1 }));
  });
});
