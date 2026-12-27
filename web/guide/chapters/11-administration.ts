import type { Locator } from "@playwright/test";
import { film, opening, type Film } from "../study";

const F: Film = {
  id: "11-administration",
  chapter: 11,
  title: { en: "People, roles and processes", it: "Persone, ruoli e processi" },
  intro: {
    en: "Check roles, set a joint approval threshold and verify the portal through user simulation.",
    it: "Verifica i ruoli, imposta una soglia per la firma congiunta e controlla il portale in simulazione.",
  },
  points: {
    en: [
      "Invite a person and give them a role",
      "Decide who approves, and above which amount",
      "Processes, fields and modules",
      "The audit log and going back to a version",
    ],
    it: [
      "Invitare una persona e darle un ruolo",
      "Decidere chi approva, e sopra quale importo",
      "Processi, campi e moduli",
      "Il registro di audit e il ritorno a una versione",
    ],
  },
  next: { en: "Next: a worked example, from start to finish.", it: "Poi: un esempio completo, dall'inizio alla fine." },
};

/** Porta un elemento a metà schermo, così la didascalia in basso non lo copre. */
const mid = (l: Locator) => l.evaluate((e) => e.scrollIntoView({ block: "center" }));

film(F, async (s) => {
  s.page.setDefaultTimeout(20_000);
  await s.page.addInitScript(() => {
    document.addEventListener("DOMContentLoaded", () => {
      const st = document.createElement("style");
      st.textContent = "main::after{content:'';display:block;height:260px}";
      document.head.append(st);
    });
  });
  const n = String(10 + Math.floor(Math.random() * 89));
  const email = `matteo.rinaldi${n}@demo.test`;
  const nav = s.page.getByRole("navigation", { name: s.t("Main navigation", "Navigazione principale") });
  void nav;

  await s.login("admin", "/settings");
  await opening(s, F);

  // ---- 1. Persone
  await s.step(
    {
      en: "Admin Demo administers Demo S.p.A. Configuration gathers every setting in one place, by goal.",
      it: "Admin Demo amministra Demo S.p.A. «Configurazione» raccoglie tutte le impostazioni in un posto, per obiettivo.",
    },
    async () => {
      await s.spot(s.page.getByRole("heading", { level: 1 }));
    },
  );
  await s.step(
    {
      en: "A new colleague, Matteo Rinaldi, joins the mobile team. People, roles and groups is where he starts.",
      it: "Un nuovo collega, Matteo Rinaldi, entra nel team mobile. Si parte da «Persone, ruoli e gruppi».",
    },
    async () => {
      await s.click(
        s.page
          .getByRole("link", { name: new RegExp(s.t("People, roles and groups", "Persone, ruoli e gruppi")) })
          .first(),
      );
      await s.page.waitForURL(/\/settings\/people/);
      await s.settle();
    },
  );
  await s.step(
    {
      en: "Add person opens a short form: email, name, and whether he works in Regia or only follows his own requests.",
      it: "«Aggiungi persona» apre un breve modulo: email, nome e se lavora in Regia o segue solo le proprie richieste.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: s.t("Add person", "Aggiungi persona"), exact: true }));
      await s.type(s.page.getByLabel(/^Email/), email);
      await s.type(s.page.getByLabel(s.t(/^Display name/, /^Nome visualizzato/)), "Matteo Rinaldi");
    },
  );
  await s.step(
    {
      en: "He gets the Editor role, the everyday role of whoever works on requests, and joins the Tecnologia group.",
      it: "Riceve il ruolo Editor, quello di chi lavora sulle richieste, ed entra nel gruppo Tecnologia.",
    },
    async () => {
      const panel = s.page
        .locator("aside, [role=complementary], form")
        .filter({ has: s.page.getByLabel(/^Email/) })
        .last();
      await s.click(panel.getByRole("checkbox", { name: /^Editor/ }));
      await s.click(panel.getByRole("checkbox", { name: /^Tecnologia/ }));
    },
  );
  await s.step(
    {
      en: "Invite creates a single-use link. Share it privately. We stop here before generating it.",
      it: "«Invita» crea un link monouso da consegnare in privato. Qui ci fermiamo prima di generarlo.",
    },
    async () => {
      await s.spot(s.page.getByRole("button", { name: s.t("Invite", "Invita"), exact: true }));
      await s.settle();
    },
  );
  await s.step(
    {
      en: "The Roles tab lists the system roles, each with a sentence saying what it allows.",
      it: "La scheda «Ruoli» elenca i ruoli di sistema, ognuno con una frase che dice che cosa permette.",
    },
    async () => {
      await s.page.goto("/settings/people");
      await s.click(s.page.getByRole("tab", { name: s.t("Roles", "Ruoli"), exact: true }));
      await s.settle();
    },
  );
  await s.step(
    {
      en: "Finance, for example, prepares budgets and sees rates. Roles apply to a person or to a whole group.",
      it: "«Finanza», per esempio, prepara i budget e vede le tariffe. I ruoli valgono per una persona o per un intero gruppo.",
    },
    async () => {
      const row = s.page.getByText(/^Finanza$/).first();
      await mid(row);
      await s.spot(row.locator("xpath=ancestor::*[self::li or self::tr or self::div][2]"));
    },
  );

  await s.step(
    {
      en: "Who does what shows who can work in each module and where only Admin can act.",
      it: "«Chi fa cosa» indica chi può operare in ciascun modulo e dove può intervenire solo Admin.",
    },
    async () => {
      await s.click(s.page.getByRole("tab", { name: s.t("Who does what", "Chi fa cosa"), exact: true }));
      await s.spot(s.page.getByTestId("compito-element_write"));
    },
  );

  // ---- 2. Chi approva
  await s.step(
    {
      en: "Now the approvals. «Who approves» shows every approval flow in one page: who signs, in which order, above what.",
      it: "Ora le approvazioni. «Chi approva» mostra tutti gli iter in una pagina: chi firma, in che ordine, sopra quale soglia.",
    },
    async () => {
      await s.page.goto("/settings/who-approves");
      await s.settle();
      await s.spot(s.page.getByRole("heading", { level: 1 }));
    },
  );
  const transfers = s.page.getByRole("region", {
    name: s.t("Moves between the items of a budget", "Spostamenti tra le voci di un budget"),
    exact: true,
  });
  await s.step(
    {
      en: "Take the moves between the items of a budget: up to 10,000 € nobody signs, above it the PMO does. Finance manages this flow.",
      it: "Prendiamo gli spostamenti tra le voci di un budget: fino a 10.000 € non firma nessuno, sopra firma la PMO. Lo gestisce la Finanza.",
    },
    async () => {
      await mid(transfers);
      const toggle = transfers.getByTestId("chi-approva-apri");
      if ((await toggle.getAttribute("aria-expanded")) === "false") await s.click(toggle);
      await s.spot(transfers);
    },
  );
  await s.step(
    {
      en: "Edit opens the selectors. Add a threshold inserts a new row before «Above», with the same approvers as the last.",
      it: "«Modifica» apre i menu. «Aggiungi una soglia» inserisce una riga prima di «Oltre», con gli stessi approvatori dell'ultima.",
    },
    async () => {
      await s.click(transfers.getByRole("button", { name: s.t("Edit", "Modifica"), exact: true }));
      await s.click(transfers.getByRole("button", { name: s.t("Add a threshold", "Aggiungi una soglia") }));
    },
  );
  const rows = transfers.getByTestId("chi-approva-soglia");
  await s.step(
    {
      en: "The new threshold is 50,000 €. Above it, finance must sign together with the PMO: «Add someone who approves together».",
      it: "La nuova soglia è 50.000 €. Sopra, deve firmare anche la finanza insieme alla PMO: «Aggiungi chi approva insieme».",
    },
    async () => {
      const amount = rows.nth(1).getByRole("textbox").or(rows.nth(1).getByRole("spinbutton")).first();
      await s.type(amount, "");
      await amount.fill("50000");
      const last = rows.last();
      await s.click(
        last
          .getByRole("button", { name: s.t("Add someone who approves together", "Aggiungi chi approva insieme") })
          .or(
            last.getByRole("link", { name: s.t("Add someone who approves together", "Aggiungi chi approva insieme") }),
          )
          .first(),
      );
      await s.click(last.getByRole("combobox").last());
      await s.type(s.page.getByRole("combobox", { name: /^(Search|Cerca)/ }), "Finanza");
      await s.click(s.page.getByRole("option", { name: "Finanza", exact: true }));
    },
  );
  const cambia = transfers.getByTestId("chi-approva-cambia");
  await s.step(
    {
      en: "Before publishing, «What changes if you publish» says it in plain sentences. Approvals already open keep the old rules.",
      it: "Prima di pubblicare, «Cosa cambia se pubblichi» lo dice in frasi. Le approvazioni già aperte restano con le regole di prima.",
    },
    async () => {
      await mid(cambia);
      await s.spot(cambia);
    },
  );
  await s.step(
    {
      en: "Publish makes it effective. An administrator publishes directly; for others a second person must approve.",
      it: "«Pubblica» lo rende effettivo. Chi amministra pubblica direttamente; per gli altri serve la seconda approvazione.",
    },
    async () => {
      await s.click(cambia.getByRole("button", { name: s.t("Publish", "Pubblica"), exact: true }));
      await s.settle();
      await mid(transfers);
    },
  );
  await s.step(
    {
      en: "Previous versions keep who wrote each one and when. Every change also lands in the audit log.",
      it: "«Versioni precedenti» ricorda chi ha scritto ogni versione e quando. Ogni modifica finisce anche nel registro di audit.",
    },
    async () => {
      const prev = transfers.getByText(s.t("Previous versions", "Versioni precedenti"), { exact: true });
      await s.click(prev);
      await s.spot(transfers.getByTestId("chi-approva-storico"));
    },
  );

  await s.step(
    {
      en: "Changed your mind? «Go back to this version» loads the old rules into a new change: nothing is lost.",
      it: "Ripensamenti? «Torna a questa versione» carica le vecchie regole in una nuova modifica: non si perde niente.",
    },
    async () => {
      await s.click(
        transfers
          .getByRole("button", { name: s.t("Go back to this version", "Torna a questa versione") })
          .or(transfers.getByRole("link", { name: s.t("Go back to this version", "Torna a questa versione") }))
          .last(),
      );
      await mid(cambia);
      await s.spot(cambia);
    },
  );
  await s.step(
    {
      en: "Publish again: a new version is born with the old rules, and the versions before it stay in the list.",
      it: "Si pubblica di nuovo: nasce una versione nuova con le vecchie regole, e quelle di prima restano nell'elenco.",
    },
    async () => {
      await s.click(cambia.getByRole("button", { name: s.t("Publish", "Pubblica"), exact: true }));
      await s.settle();
      await mid(transfers);
      const toggle = transfers.getByTestId("chi-approva-apri");
      if ((await toggle.getAttribute("aria-expanded")) === "false") await s.click(toggle);
      await s.spot(transfers);
    },
  );

  // ---- 3. Processi
  await s.step(
    {
      en: "Processes: each kind of item has its own. Here is the one for requests, with its phases, transitions and rules.",
      it: "Processi: ogni tipo di elemento ha il suo. Ecco quello delle richieste, con fasi, passaggi e regole.",
    },
    async () => {
      await s.page.goto("/processes");
      await s.settle();
      const link = s.page.getByRole("link", { name: /Ciclo di vita della domanda/ }).first();
      await mid(link);
      await s.click(link);
      await s.page.waitForURL(/\/processes\/demand_standard/);
      await s.settle();
    },
  );
  await s.step(
    {
      en: "The editor draws the phases and the transitions between them. Changes go to a draft first, never straight to work.",
      it: "L'editor disegna le fasi e i passaggi tra l'una e l'altra. Le modifiche vanno prima in una bozza, mai dritte nel lavoro.",
    },
    async () => {
      const tab = s.page.getByRole("tab", { name: "Editor", exact: true });
      await mid(tab);
      await s.spot(tab.locator("xpath=ancestor::*[self::div][3]"));
    },
  );
  await s.step(
    {
      en: "Controls are conditions to pass before a transition: for example, a cost estimate must be present.",
      it: "I controlli sono condizioni da superare prima di un passaggio: per esempio, deve esserci una stima di costo.",
    },
    async () => {
      const h = s.page.getByRole("heading", { name: s.t("Checks", "Controlli"), exact: true }).first();
      await mid(h);
      await s.spot(h.locator("xpath=ancestor::section[1]"));
    },
  );
  await s.step(
    {
      en: "Making a field required has a guided path: pick the process, the phase to enter and the field.",
      it: "Per rendere obbligatorio un campo c'è un percorso guidato: scegli il processo, la fase da raggiungere e il campo.",
    },
    async () => {
      await s.page.goto("/settings/actions/campo?object=demand_standard");
      await s.settle();

      await s.click(s.page.getByRole("combobox", { name: s.t("To enter which phase", "Per entrare in quale fase") }));
      await s.click(s.page.getByRole("option", { name: "Approvazione", exact: true }));
      await s.click(s.page.getByRole("combobox", { name: s.t("Which field", "Quale campo") }));
      await s.click(s.page.getByRole("option", { name: /Benefici attesi/ }).first());
    },
  );
  await s.step(
    {
      en: "Next shows the preview in plain words. She stops here: the change stays unpublished and nobody's requests move.",
      it: "«Avanti» mostra l'anteprima in parole semplici. Qui si ferma: la modifica non viene pubblicata e nessuna richiesta si muove.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: s.t("Next", "Avanti"), exact: true }));
      await s.settle();
    },
  );
  await s.step(
    {
      en: "She leaves the guided path here: nothing was published, and the processes stay exactly as they were.",
      it: "Si lascia il percorso guidato così: niente è stato pubblicato e i processi restano come erano.",
    },
    async () => {
      await s.spot(s.page.getByRole("heading", { level: 1 }));
    },
  );

  // ---- 4. Moduli, modifiche da approvare, registro
  await s.step(
    {
      en: "Modules turn whole areas on or off for the organisation. Switched-off data is kept, not lost.",
      it: "I moduli accendono o spengono intere aree per l'organizzazione. I dati di un modulo spento si conservano.",
    },
    async () => {
      await s.page.goto("/settings/modules");
      await s.settle();
      await s.spot(s.page.getByRole("heading", { level: 1 }));
    },
  );
  await s.step(
    {
      en: "Sensitive changes made by non-administrators wait for a second person. The list says which ones.",
      it: "Le modifiche delicate di chi non è amministratore aspettano una seconda persona. L'elenco dice quali.",
    },
    async () => {
      await s.page.goto("/settings/proposals");
      await s.settle();
      const h = s.page.getByRole("heading", {
        name: s.t("What needs a second approval", "Cosa passa dalla seconda approvazione"),
      });
      await mid(h);
      await s.spot(h.locator("xpath=ancestor::section[1]"));
    },
  );
  await s.step(
    {
      en: "To check the Business portal, Admin opens user simulation and checks Luca’s roles.",
      it: "Per verificare il portale Business, Admin apre la simulazione e controlla i ruoli di Luca.",
    },
    async () => {
      await s.click(s.page.getByTestId("simula-apri"));
      const panel = s.page.getByTestId("simula-finestra");
      await s.type(panel.getByRole("searchbox"), "Luca Neri");
      await s.click(panel.getByTestId("simula-persona").filter({ hasText: "Luca Neri" }));
      await s.spot(panel.getByTestId("simula-scheda").filter({ visible: true }));
      await s.photo();
    },
  );
  await s.step(
    {
      en: "During simulation Luca’s permissions apply. Actions are real and the audit log records both people.",
      it: "In simulazione valgono i permessi di Luca. Le azioni sono reali e il registro identifica entrambi.",
    },
    async () => {
      await s.click(s.page.getByTestId("simula-entra").filter({ visible: true }));
      await s.page.waitForURL(/portal/);
      await s.spot(s.page.getByTestId("simula-barra"));
    },
  );
  await s.step(
    {
      en: "End simulation to return to full Admin access.",
      it: "Esci dalla simulazione per tornare alla piena operatività di Admin.",
    },
    async () => {
      await s.click(s.page.getByTestId("simula-torna"));
      await s.page.getByTestId("simula-apri").waitFor();
    },
  );
  await s.step(
    {
      en: "The audit log records who changed what and when, in plain sentences. Here are the changes just made.",
      it: "Il registro di audit scrive chi ha cambiato che cosa e quando, in frasi chiare. Ecco le modifiche appena fatte.",
    },
    async () => {
      await s.page.goto("/settings/audit");
      await s.settle();
      await s.spot(s.page.getByRole("heading", { level: 1 }));
    },
  );
  await s.step({
    en: "Roles, approvers, process phases and required fields are this organisation's own: you change them in Configuration.",
    it: "Ruoli, approvatori, fasi dei processi e campi obbligatori sono quelli di questa organizzazione: si cambiano in Configurazione.",
  });
});
