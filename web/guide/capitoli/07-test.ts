import { film, opening, type Film } from "../studio";
import type { Studio } from "../studio";

const F: Film = {
  id: "07-test",
  chapter: 7,
  title: { en: "Testing: cases, plans and runs", it: "Test: casi, piani ed esecuzione" },
  intro: {
    en: "Instant payments are ready for Mobile app 3.2.0. Before the release, the test team proves them: cases, a cycle, a run and a bug.",
    it: "I bonifici istantanei sono pronti per l'App mobile 3.2.0. Prima del rilascio il team di test li prova: casi, ciclo, esecuzione e difetto.",
  },
  points: {
    en: [
      "Write the test cases with their steps",
      "Plan a cycle for version 3.2.0",
      "Run a case step by step",
      "Open a bug from the failed step",
    ],
    it: [
      "Scrivere i casi di test con i passi",
      "Pianificare un ciclo per la versione 3.2.0",
      "Eseguire un caso passo per passo",
      "Aprire il difetto dal passo fallito",
    ],
  },
  next: { en: "Next: risks, incidents and compliance.", it: "Poi: rischi, incidenti e conformità." },
};

async function api(s: Studio, method: string, path: string, data?: unknown) {
  const r = await s.page.request.fetch(path, { method, data });
  if (!r.ok()) throw new Error(`${method} ${path}: ${r.status()} ${(await r.text()).slice(0, 200)}`);
  const t = await r.text();
  return t ? JSON.parse(t) : null;
}

film(F, async (s) => {
  s.page.setDefaultTimeout(12_000);
  // Dati preparati fuori ripresa, come amministratore.
  await s.login("admin", "/");
  const change = `CHG00${Math.floor(10000 + Math.random() * 89999)}`;
  const folderName = s.t("Instant payments · Mobile app 3.2.0", "Bonifici istantanei · App mobile 3.2.0");
  const teams = await api(s, "GET", "/api/v1/work/teams");
  const team = teams.items.find((item: { name: string }) => item.name === "Mobile");
  const space = team.space_key ?? (await api(s, "POST", "/api/v1/work/spaces", { team_id: team.id, key: "MOB" })).key;
  const plan = await api(s, "GET", `/api/v1/testing/plan?space=${space}`);
  const folder =
    plan.folders.find((f: { name: string }) => f.name === folderName) ??
    (await api(s, "POST", "/api/v1/testing/folders", { space, name: folderName }));
  const mk = async (title: string, steps: { action: string; expected: string; data?: string }[]) => {
    const found = await api(s, "GET", `/api/v1/testing/plan?space=${space}&q=${encodeURIComponent(title)}`);
    const hit = found.items.find((c: { title: string }) => c.title === title);
    if (hit) return hit.key as string;
    return (
      await api(s, "POST", "/api/v1/testing/cases", {
        space,
        folder_id: folder.id,
        application: "APP-MOB",
        title,
        steps,
      })
    ).key as string;
  };
  const t1 = s.t("Instant transfer under the daily limit", "Bonifico istantaneo sotto il limite giornaliero");
  const t2 = s.t(
    "Transfer over the limit: refusal with a clear message",
    "Bonifico oltre il limite: rifiuto con messaggio chiaro",
  );
  const t3 = s.t("Beneficiary not reachable", "Beneficiario non raggiungibile");
  const k1 = await mk(t1, [
    {
      action: s.t("In the app, choose Instant transfer", "Nell'app scegli «Bonifico istantaneo»"),
      expected: s.t("The transfer form opens", "Si apre il modulo del bonifico"),
    },
    {
      action: s.t(
        "Enter an amount below the daily limit and confirm",
        "Inserisci un importo sotto il limite giornaliero e conferma",
      ),
      expected: s.t("The transfer is accepted", "Il bonifico è accettato"),
      data: "EUR 1.200,00",
    },
    {
      action: s.t("Check the balance and the receipt", "Controlla il saldo e la ricevuta"),
      expected: s.t("The amount is debited and a receipt is shown", "L'importo è addebitato e compare la ricevuta"),
    },
  ]);
  const k2 = await mk(t2, [
    {
      action: s.t("Choose Instant transfer", "Scegli «Bonifico istantaneo»"),
      expected: s.t("The transfer form opens", "Si apre il modulo del bonifico"),
    },
    {
      action: s.t(
        "Enter an amount above the daily limit and confirm",
        "Inserisci un importo oltre il limite giornaliero e conferma",
      ),
      expected: s.t(
        "The transfer is refused with the message «Daily limit of EUR 50,000 exceeded»",
        "Il bonifico è rifiutato col messaggio «Superato il limite giornaliero di 50.000 euro»",
      ),
      data: "EUR 60.000,00",
    },
    {
      action: s.t("Check the balance", "Controlla il saldo"),
      expected: s.t("The balance has not changed", "Il saldo non è cambiato"),
    },
  ]);
  // Un giro precedente può aver lasciato il terzo caso nella cartella: si toglie, perché lo si crea in ripresa.
  const old = await api(s, "GET", `/api/v1/testing/plan?space=${space}&q=${encodeURIComponent(t3)}`);
  for (const c of old.items)
    if (c.title === t3) await api(s, "PUT", `/api/v1/testing/cases/${c.key}`, { folder_id: "" });
  const mobile = (await api(s, "GET", "/api/v1/architecture/applications?q=APP-MOB")).items.find(
    (a: { code: string }) => a.code === "APP-MOB",
  );
  const cycle = await api(s, "POST", "/api/v1/testing/cycles", {
    name: s.t("Instant payments acceptance", "Collaudo dei bonifici istantanei"),
    application: mobile.id,
    version: "3.2.0",
    environment: s.t("acceptance", "collaudo"),
    kind: "accettazione",
    change_number: change,
  });
  // Un collega ha già eseguito il primo caso: superato.
  await api(s, "POST", `/api/v1/testing/cycles/${cycle.id}/items`, { cases: [k1] });
  const cyc = await api(s, "GET", `/api/v1/testing/cycles/${cycle.id}`);
  const run1 = await api(s, "POST", `/api/v1/testing/items/${cyc.items[0].id}/runs`);
  for (const n of [1, 2, 3]) await api(s, "PUT", `/api/v1/testing/runs/${run1.id}/steps/${n}`, { status: "passed" });
  await api(s, "POST", `/api/v1/testing/runs/${run1.id}/finish`, {});
  const t3Title = t3;
  // Il rilascio dell'app mobile con lo stesso numero di change, come lo manderebbe la pipeline.
  const tok = await api(s, "POST", "/api/v1/me/tokens", {
    name: "pipeline guide 07",
    expires_in_days: 1,
    scopes: ["devsecops.write"],
  });
  const rel = await s.page.request.fetch("/api/v1/devsecops/releases", {
    method: "POST",
    headers: { Authorization: `Bearer ${tok.token}` },
    data: {
      format: "regia.devsecops/v1",
      service: { name: "app-mobile", repository: "banca/app-mobile", provider: "github", application: "APP-MOB" },
      environment: "staging",
      version: "3.2.0",
      change_number: change,
      at: new Date(Date.now() - 3600e3).toISOString(),
    },
  });
  if (!rel.ok()) throw new Error("rilascio: " + (await rel.text()).slice(0, 200));

  await s.login("admin", `/test?spazio=${space}`);
  await opening(s, F);
  await s.step(
    {
      en: "The bank's test team opens Test. The plan keeps cases in folders, one folder for each release.",
      it: "Il team di test della banca apre «Test». Il piano tiene i casi in cartelle, una per ogni rilascio.",
    },
    async () => {
      await s.click(
        s.page
          .getByRole("complementary", { name: s.t("Folders", "Cartelle") })
          .getByRole("button", { name: new RegExp("^" + folderName.slice(0, 12)) }),
      );
    },
  );
  await s.step(
    {
      en: "In the folder for Mobile app 3.2.0, two cases on instant payments are already written.",
      it: "Nella cartella dell'App mobile 3.2.0 due casi sui bonifici istantanei sono già scritti.",
    },
    async () => {
      await s.spot(s.page.getByRole("region", { name: s.t("Test cases", "Casi di test") }));
    },
  );
  await s.step(
    {
      en: "One scenario is missing: the beneficiary's bank cannot be reached. Add it with New case.",
      it: "Manca uno scenario: la banca del beneficiario non risponde. Aggiungilo con «Nuovo caso».",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: s.t("New case", "Nuovo caso"), exact: true }));
      await s.type(s.page.getByRole("dialog").getByLabel(s.t("Title", "Titolo")), t3Title);
    },
  );
  await s.step(
    {
      en: "Create the case and write its steps: the case opens on the Steps tab.",
      it: "Crea il caso e scrivi i passi: si apre la scheda dei passi.",
    },
    async () => {
      await s.click(
        s.page
          .getByRole("dialog")
          .getByRole("button", { name: s.t("Create and write the steps", "Crea e scrivi i passi") }),
      );
    },
  );
  const steps = s.page.getByRole("form", { name: s.t("Steps", "Passi") });
  await s.scroll(250);
  await s.step(
    {
      en: "Say what must be true first, then the action and the result you expect.",
      it: "Scrivi cosa deve valere prima, poi l'azione e il risultato atteso.",
    },
    async () => {
      await s.type(
        steps.getByLabel(s.t("Preconditions", "Precondizioni")),
        s.t(
          "The beneficiary's bank is switched off in the test environment",
          "La banca del beneficiario è spenta nell'ambiente di prova",
        ),
      );
      await s.type(
        steps.getByLabel(s.t("Action", "Azione")).first(),
        s.t("Send an instant transfer to that bank", "Invia un bonifico istantaneo a quella banca"),
      );
      await s.type(
        steps.getByLabel(s.t("Expected result", "Risultato atteso")).first(),
        s.t("The app says the beneficiary is not reachable", "L'app dice che il beneficiario non è raggiungibile"),
      );
    },
  );
  await s.step(
    {
      en: "Add a step and save. Every save is a new version, and runs remember the version they used.",
      it: "Aggiungi un passo e salva. Ogni salvataggio è una versione nuova e le esecuzioni ricordano quale hanno usato.",
    },
    async () => {
      await s.click(steps.getByRole("button", { name: s.t("Add a step", "Aggiungi un passo") }));
      await s.type(steps.getByLabel(s.t("Action", "Azione")).nth(1), s.t("Check the balance", "Controlla il saldo"));
      await s.type(
        steps.getByLabel(s.t("Expected result", "Risultato atteso")).nth(1),
        s.t("No money has left the account", "Nessun importo è uscito dal conto"),
      );
      await s.click(steps.getByRole("button", { name: s.t("Save the steps", "Salva i passi") }));
    },
  );

  await s.step(
    {
      en: "From the release, open acceptance testing. Check the application, version 3.2.0 and change.",
      it: "Dal rilascio apri il collaudo. Controlla applicazione, versione 3.2.0 e change.",
    },
    async () => {
      await s.page.goto(
        `/test/cicli?stato=all&app=${mobile.id}&versione=3.2.0&change=${encodeURIComponent(change)}&tipo=accettazione`,
      );
      await s.spot(s.page.getByTestId("release-test-scope"));
    },
  );
  await s.step(
    {
      en: "Open it. The change number ties the cycle to the release certification.",
      it: "Aprilo. Il numero di change lega il ciclo alla certificazione del rilascio.",
    },
    async () => {
      await s.click(s.page.getByRole("link", { name: cycle.name }).first());
      await s.spot(
        s.page
          .getByRole("region", { name: s.t("Cycle details", "Dettagli del ciclo") })
          .or(s.page.getByRole("heading", { name: cycle.name }))
          .first(),
      );
    },
  );
  await s.step(
    {
      en: "Plan cases adds the whole folder. The case a colleague already ran stays as it is.",
      it: "«Pianifica casi» aggiunge l'intera cartella. Il caso già eseguito da un collega resta com'è.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: s.t("Plan cases", "Pianifica casi") }));
      const dlg = s.page.getByRole("dialog");
      const sp = dlg.getByRole("combobox", { name: s.t("Space", "Spazio") });
      if (!((await sp.textContent()) ?? "").includes(space)) {
        await s.click(sp);
        await s.click(s.page.getByRole("option", { name: new RegExp(`\\(${space}\\)`) }));
      }
      await s.click(
        dlg.getByRole("combobox", { name: s.t(/^All the cases of a folder/, /^Tutti i casi di una cartella/) }),
      );
      await s.click(s.page.getByRole("option", { name: folderName }));
      await s.click(dlg.getByRole("button", { name: s.t("Add to the cycle", "Aggiungi al ciclo") }));
      await s.page.keyboard.press("Escape");
    },
  );
  const items = s.page.getByRole("region", { name: s.t("Planned cases", "Casi pianificati") });
  await s.step(
    {
      en: "Check the case revisions before running. A draft can still need review for this release.",
      it: "Controlla le revisioni dei casi prima di eseguirli. Una bozza può richiedere ancora un riesame.",
    },
    async () => {
      const revisions = s.page.getByTestId("revisioni-collaudo");
      if ((await revisions.getAttribute("open")) === null) await s.click(revisions.locator("summary"));
      await s.spot(revisions);
      await s.photo();
    },
  );
  await s.step(
    {
      en: "Now run the over-the-limit case. Run opens it step by step.",
      it: "Ora esegui il caso oltre il limite. «Esegui» lo apre passo per passo.",
    },
    async () => {
      await s.click(
        items
          .getByRole("listitem")
          .filter({ hasText: t2 })
          .getByRole("button", { name: s.t("Run", "Esegui") }),
      );
    },
  );
  const step = (n: number) => s.page.getByRole("listitem", { name: s.t(`Step ${n}`, `Passo ${n}`) });
  await s.step(
    {
      en: "The form opens as expected: mark the first step as Passed.",
      it: "Il modulo si apre come previsto: segna il primo passo come «Superato».",
    },
    async () => {
      await s.click(step(1).getByRole("button", { name: s.t("Passed", "Superato") }));
    },
  );
  await s.step(
    {
      en: "Above the limit the app shows a generic technical error, not the message the case expects.",
      it: "Oltre il limite l'app mostra un errore tecnico generico, non il messaggio atteso dal caso.",
    },
    async () => {
      await s.click(step(2).getByRole("button", { name: s.t("Failed", "Fallito") }));
      await s.type(
        step(2).getByLabel(s.t("Actual result", "Risultato effettivo")),
        s.t("The app says «Technical error 500»", "L'app dice «Errore tecnico 500»"),
      );
    },
  );
  await s.step(
    {
      en: "Create the bug from this step: Regia fills in case, version, data, expected and actual result.",
      it: "Crea il bug da questo passo: Regia compila caso, versione, dati, risultato atteso ed effettivo.",
    },
    async () => {
      await s.click(
        step(2).getByRole("button", { name: s.t("Create the bug from this step", "Crea il bug da questo passo") }),
      );
      await s.pause(1500);
      await s.click(s.page.getByRole("dialog").getByRole("button", { name: s.t("Create the bug", "Crea il bug") }));
    },
  );
  await s.step(
    {
      en: "The last step passes: no money moved. Then finish: a failed step makes the whole case fail.",
      it: "L'ultimo passo è superato: nessun importo è uscito. Poi concludi: un passo fallito fa fallire tutto il caso.",
    },
    async () => {
      await s.click(step(3).getByRole("button", { name: s.t("Passed", "Superato") }));
      await s.click(s.page.getByRole("button", { name: s.t("Finish", "Concludi") }));
    },
  );
  await s.step(
    {
      en: "Back in the cycle: one case passed, one failed, one still to run, and the bug is listed.",
      it: "Di nuovo nel ciclo: un caso superato, uno fallito, uno da eseguire, e il bug è nell'elenco.",
    },
    async () => {
      await s.page.goto(`/test/cicli/${cycle.id}`);
      await s.settle();
      await s.page
        .getByRole("heading", { name: s.t("Defects found", "Difetti trovati") })
        .evaluate((el) => el.scrollIntoView({ block: "center" }));
      await s.pause(500);
    },
  );
  await s.step(
    {
      en: "The result follows the change number: it also appears in the release certification.",
      it: "L'esito segue il numero di change: lo ritrovi anche nella certificazione del rilascio.",
    },
    async () => {
      await s.scroll(-900);
      await s.click(s.page.getByRole("link", { name: change }).first());
    },
  );
  await s.step(
    {
      en: "The certification gathers the cycle's results and the open bug, ready to paste into the change.",
      it: "La certificazione raccoglie gli esiti del ciclo e il bug aperto, pronta da incollare nella change.",
    },
    async () => {
      await s.scroll(600);
    },
  );
  await s.step(
    {
      en: "Roles, case types and gate rules are this organisation's own: you change them in Configuration.",
      it: "Ruoli, tipi di caso e regole del gate sono di questa organizzazione: si cambiano in Configurazione.",
    },
    async () => {
      await s.page.goto("/configurazione/test");
      await s.settle();
      await s.page
        .getByText(s.t("Space for new automated cases", "Spazio dei casi automatici nuovi"))
        .first()
        .waitFor();
      await s.pause(800);
      await s.spot(s.page.getByText(s.t("Test tool", "Strumento dei test"), { exact: true }).first());
    },
  );
});
