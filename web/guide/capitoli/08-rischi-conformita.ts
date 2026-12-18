import type { Locator } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import type { Studio } from "../studio";

const F: Film = {
  id: "08-rischi-conformita",
  chapter: 8,
  title: { en: "Risks, incidents and compliance", it: "Rischi, incidenti e conformità" },
  intro: {
    en: "After the release, instant payments stopped for 40 minutes. Three people turn the incident into decisions: classify, assess, prove.",
    it: "Dopo il rilascio i bonifici istantanei si sono fermati per 40 minuti. Tre persone trasformano l'incidente in decisioni: classificare, valutare, documentare.",
  },
  points: {
    en: [
      "The incident manager classifies the incident and reads the notification clock",
      "The risk manager records, assesses and treats the risk it reveals",
      "The compliance officer follows the control and the access review",
    ],
    it: [
      "L'incident manager classifica l'incidente e legge l'orologio delle notifiche",
      "La risk manager registra, valuta e tratta il rischio che ne emerge",
      "La compliance officer segue il controllo e la revisione degli accessi",
    ],
  },
  next: { en: "Next: architecture.", it: "Poi: architettura." },
};

async function api(s: Studio, method: string, path: string, data?: unknown) {
  const r = await s.page.request.fetch(path, { method, data });
  if (!r.ok()) throw new Error(`${method} ${path}: ${r.status()} ${(await r.text()).slice(0, 200)}`);
  const t = await r.text();
  return t ? JSON.parse(t) : null;
}

/** Sceglie una voce da un selettore comune, come una persona: apre l'elenco e clicca la voce. */
async function pick(s: Studio, trigger: Locator, option: string | RegExp) {
  await s.click(trigger);
  await s.click(s.page.getByRole("option", { name: option }).first());
}

film(F, async (s) => {
  s.page.setDefaultTimeout(12_000);
  // ---- Dati preparati fuori ripresa ----
  const incTitle = s.t(
    "Instant payments unavailable for 40 minutes",
    "Bonifici istantanei non disponibili per 40 minuti",
  );
  const riskTitle = s.t(
    "Single-provider dependency for instant payments",
    "Dipendenza da un solo fornitore per i bonifici istantanei",
  );
  const reviewTitle = s.t("Q4 access review: channels team", "Revisione accessi Q4: squadra canali");

  await s.login("incidenti", "/");
  const inc = await api(s, "POST", "/api/v1/incidents", {
    title: incTitle,
    description: s.t(
      "After release Mobile app 3.2.0 customers could not send instant transfers for 40 minutes.",
      "Dopo il rilascio dell'App mobile 3.2.0 i clienti non hanno potuto inviare bonifici istantanei per 40 minuti.",
    ),
    detected_at: new Date(Date.now() - 2 * 3_600_000).toISOString(),
    downtime_minutes: 40,
    clients_affected: 120000,
    clients_affected_pct: 14,
    economic_impact_cents: 15000000,
    reputational: true,
    impacted: ["ARC-5", "ARC-3"],
  });
  const incKey: string = inc.key;

  // Una campagna di revisione degli accessi già chiusa, preparata dall'amministratore.
  await s.login("admin", "/");
  const reviews = await api(s, "GET", "/api/v1/access-reviews");
  if (!(reviews.items ?? reviews).find((c: { title: string }) => c.title === reviewTitle)) {
    const groups = await api(s, "GET", "/api/v1/admin/groups");
    const g = groups.items.find((x: { name: string }) => x.name === "Squadra canali");
    const me = await api(s, "GET", "/api/v1/me");
    const c = await api(s, "POST", "/api/v1/access-reviews", {
      kind: "regia",
      title: reviewTitle,
      default_reviewer_id: me.active_tenant.member_id,
      scope: { parts: ["groups"], groups: [g.id] },
    });
    await api(s, "POST", `/api/v1/access-reviews/${c.number}/launch`, {});
    const items = await api(s, "GET", `/api/v1/access-reviews/${c.number}/items`);
    const ids = (items.items ?? items).map((x: { id: string }) => x.id);
    if (ids.length)
      await api(s, "POST", `/api/v1/access-reviews/${c.number}/decide`, { ids, decision: "keep", note: "" });
    await api(s, "POST", `/api/v1/access-reviews/${c.number}/close`, {});
  }

  // ---- Ripresa ----
  await s.login("incidenti", "/rischi?tab=incidenti");
  await opening(s, F);

  // 1. L'incidente
  await s.step(
    {
      en: "Stefano, the incident manager, sees the incident reported after the release: Rilevato, not yet classified.",
      it: "Stefano, l'incident manager, vede l'incidente segnalato dopo il rilascio: Rilevato, ancora da classificare.",
    },
    async () => {
      await s.spot(s.page.getByRole("link", { name: new RegExp(incKey) }).first());
    },
  );
  await s.step(
    {
      en: "Open it. The impacted applications, the mobile app and payments, were linked when it was recorded.",
      it: "Aprilo. Le applicazioni impattate, app mobile e pagamenti, sono state collegate alla segnalazione.",
    },
    async () => {
      await s.click(s.page.getByRole("link", { name: new RegExp(incKey) }).first());
      await s.spot(s.page.getByText(s.t("Modulo pagamenti", "Modulo pagamenti")).first());
    },
  );
  await s.step(
    {
      en: "Details: duration, clients affected and economic impact are what the regulations measure.",
      it: "Dettagli: durata, clienti coinvolti e impatto economico sono ciò che le norme misurano.",
    },
    async () => {
      await s.click(s.page.getByRole("tab", { name: s.t("Details", "Dettagli") }));
      await s.spot(s.page.getByText(s.t("Impact and criteria", "Impatto e criteri")).first());
    },
  );
  await s.step(
    {
      en: "Classify moves the incident forward. Regia applies the active regimes, here DORA, and works out what to notify.",
      it: "«Classifica» fa avanzare l'incidente. Regia applica i regimi attivi, qui DORA, e calcola cosa notificare.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: "Classifica", exact: true }).first());
      await s.pause(500);
    },
  );
  await s.step(
    {
      en: "Each notification arrives with its own deadline: the clock starts at detection, not at classification.",
      it: "Ogni notifica ha la sua scadenza: l'orologio parte dalla rilevazione, non dalla classificazione.",
    },
    async () => {
      await s.spot(s.page.getByText(s.t("Regulatory notifications", "Notifiche normative")).first());
    },
  );
  await s.step(
    {
      en: "Regimes such as DORA and NIS2 are switched on in the configuration; this organization has DORA active.",
      it: "I regimi come DORA e NIS2 si accendono in configurazione; questa organizzazione ha DORA attivo.",
    },
    async () => {
      await s.scroll(300);
    },
  );
  await s.step(
    {
      en: "The crisis view puts the clock, the impact and the notification draft on one screen.",
      it: "La vista di crisi mette orologio, impatto e bozza della notifica in un'unica schermata.",
    },
    async () => {
      await s.page.goto(`/crisi/${incKey}`);
      await s.settle();
    },
  );

  // 2. Il rischio
  await s.step(
    {
      en: "Federica, the risk manager, sees a pattern: one provider carries every instant payment. She records the risk.",
      it: "Federica, la risk manager, vede il nodo: un solo fornitore regge tutti i bonifici istantanei. Registra il rischio.",
    },
    async () => {
      await s.login("rischi", "/rischi?tab=rischi");
      await s.click(s.page.getByRole("button", { name: s.t(/new ict risk/i, /nuovo rischio ict/i) }));
    },
  );
  const form = s.page.getByRole("form").first();
  await s.step(
    {
      en: "A clear title and a short description. The inherent assessment is the risk before any control.",
      it: "Un titolo chiaro e una descrizione breve. La valutazione inerente è il rischio prima di ogni controllo.",
    },
    async () => {
      await s.type(s.page.getByRole("textbox", { name: s.t("Risk", "Rischio"), exact: true }), riskTitle);
      await s.type(
        s.page.getByRole("textbox", { name: s.t("Description", "Descrizione"), exact: true }),
        s.t(
          "Every instant transfer goes through one payment provider: if it stops, customers cannot pay.",
          "Ogni bonifico istantaneo passa da un solo fornitore di pagamenti: se si ferma, i clienti non possono pagare.",
        ),
      );
      await pick(s, s.page.getByRole("combobox", { name: s.t("Inherent likelihood", "Probabilità inerente") }), /^4 /);
      await pick(s, s.page.getByRole("combobox", { name: s.t("Inherent impact", "Impatto inerente") }), /^4 /);
    },
  );
  await s.step(
    {
      en: "Link the exposed application, so the risk shows up on the payments module too.",
      it: "Collega l'applicazione esposta, così il rischio compare anche sul modulo pagamenti.",
    },
    async () => {
      await pick(
        s,
        s.page.getByRole("combobox", { name: s.t("Exposed application", "Applicazione esposta") }),
        /Modulo pagamenti/,
      );
      await s.click(s.page.getByRole("button", { name: s.t("Create risk", "Crea il rischio") }));
      await s.page.getByText(riskTitle, { exact: true }).first().waitFor({ state: "visible" });
    },
  );
  await s.step(
    {
      en: "The register ranks it: 16 out of 25, above the attention threshold, so it needs a decision.",
      it: "Il registro lo mette in classifica: 16 su 25, sopra la soglia d'attenzione, quindi serve una decisione.",
    },
    async () => {
      await s.spot(
        s.page
          .getByRole("link", { name: new RegExp(riskTitle.slice(0, 20)) })
          .first()
          .or(s.page.getByText(riskTitle).first()),
      );
    },
  );
  await s.step(
    {
      en: "Open the risk and choose Assess and treat in the Details tab.",
      it: "Apri il rischio e scegli «Valuta e tratta» nella scheda Dettagli.",
    },
    async () => {
      await s.click(s.page.getByText(riskTitle).first());
      await s.click(s.page.getByRole("tab", { name: s.t("Details", "Dettagli") }));
    },
  );
  await s.step(
    {
      en: "She estimates what is left once the controls work, and picks the treatment: mitigate, with a plan and a date.",
      it: "Stima ciò che resta con i controlli attivi e sceglie il trattamento: mitigare, con un piano e una data.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: s.t("Assess and treat", "Valuta e tratta") }).first());
      await pick(s, s.page.getByRole("combobox", { name: s.t("Residual likelihood", "Probabilità residua") }), /^2 /);
      await pick(s, s.page.getByRole("combobox", { name: s.t("Residual impact", "Impatto residuo") }), /^3 /);
      await pick(s, s.page.getByRole("combobox", { name: s.t("Treatment", "Trattamento"), exact: true }), /mitig/i);
      await s.type(
        s.page.getByLabel(s.t("Treatment plan", "Piano di trattamento")),
        s.t(
          "Contract a second payment provider and test the failover.",
          "Contrattualizzare un secondo fornitore di pagamenti e provare il failover.",
        ),
      );
      await s.click(
        s.page
          .locator("form", { has: s.page.getByLabel(s.t("Treatment plan", "Piano di trattamento")) })
          .getByRole("button", { name: s.t("Save", "Salva"), exact: true }),
      );
    },
  );
  await s.step(
    {
      en: "To make the treatment real, link the control that implements it: business continuity of critical functions.",
      it: "Per rendere reale il trattamento collega il controllo che lo realizza: continuità delle funzioni critiche.",
    },
    async () => {
      const link = s.page.getByRole("combobox", { name: /^(Application|Applicazione), asset,/ });
      await s.click(link);
      await s.page.getByRole("combobox", { name: /^(Search|Cerca)/ }).fill("GRC-6");
      await s.pause(800);
      await s.click(s.page.getByRole("option", { name: /GRC-6/ }).first());
      await s.click(s.page.getByRole("button", { name: s.t("Link", "Collega"), exact: true }).first());
      await s.spot(s.page.getByText(s.t("Treatment controls", "Controlli di trattamento")).first());
    },
  );

  // 3. La conformità
  await s.step(
    {
      en: "Laura, the compliance officer, opens Compliance: the same control now answers to a risk and to DORA.",
      it: "Laura, la compliance officer, apre Conformità: lo stesso controllo ora risponde a un rischio e a DORA.",
    },
    async () => {
      await s.login("conformita", "/conformita?tab=controlli");
      await s.spot(s.page.getByRole("link", { name: /GRC-6/ }).first());
    },
  );
  await s.step(
    {
      en: "Each control shows its owner, how often it is checked and how much valid evidence supports it.",
      it: "Ogni controllo mostra il responsabile, ogni quanto si verifica e quante evidenze valide lo sostengono.",
    },
    async () => {
      await s.click(s.page.getByRole("link", { name: /GRC-6/ }).first());
    },
  );
  await s.step(
    {
      en: "Access reviews feed that evidence. Franco, the auditor, can read every campaign without changing anything.",
      it: "Le revisioni degli accessi alimentano quelle evidenze. Franco, l'auditor, legge ogni campagna senza poter cambiare nulla.",
    },
    async () => {
      await s.login("revisore", "/configurazione/revisioni-accessi");
      await s.settle();
      await s.spot(s.page.getByText(reviewTitle).first());
    },
  );
  await s.step(
    {
      en: "Open the Q4 campaign: every entry was confirmed or revoked, and nothing is left undecided.",
      it: "Apri la campagna del Q4: ogni voce è stata confermata o revocata e non resta nulla da decidere.",
    },
    async () => {
      await s.click(s.page.getByText(reviewTitle).first());
    },
  );
  await s.step(
    {
      en: "Closing the campaign turned its outcome into compliance evidence, a record the auditor can follow.",
      it: "Chiudendo la campagna l'esito è diventato un'evidenza di conformità, una traccia che l'auditor può seguire.",
    },
    async () => {
      await s.spot(s.page.getByRole("link", { name: /^EVI-/ }).first());
    },
  );
  await s.step(
    {
      en: "Regimes, criteria and notification deadlines are this organisation's own: you change them in Configuration.",
      it: "Regimi, criteri e scadenze delle notifiche sono di questa organizzazione: si cambiano in Configurazione.",
    },
    async () => {
      await s.login("rischi", "/rischi?tab=configurazione");
      await s.settle();
      const norms = s.page
        .getByText(s.t("Which regulations apply to the organization", "A quali norme è soggetta l'organizzazione"))
        .first();
      await norms.waitFor();
      await s.pause(800);
      await s.spot(norms);
    },
  );
  await s.step(
    {
      en: "Preview how a threshold would affect open risks, without saving a change.",
      it: "Prova una soglia e leggi l’effetto sui rischi aperti senza salvare la modifica.",
    },
    async () => {
      const matrix = s.page.getByRole("region", { name: /^(Matrice|Matrix) / }).first();
      await s.click(matrix.getByRole("button", { name: s.t("Edit", "Modifica"), exact: true }));
      const field = matrix.getByLabel(s.t("Attention threshold", "Soglia di attenzione"));
      await s.click(field);
      await field.fill((await field.inputValue()) === "1" ? "2" : "1");
      await s.spot(matrix.getByTestId("anteprima-soglia"));
      await s.photo();
    },
  );
});
