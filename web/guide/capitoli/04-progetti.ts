import { call } from "../../e2e/fixtures";
import { chiudiStory, progettoBonifici } from "../bonifici";
import { film, opening, type Film, type Studio } from "../studio";

const F: Film = {
  id: "04-progetti",
  chapter: 4,
  title: { en: "Projects: from plan to work packages", it: "Progetti: dal piano ai work package" },
  intro: {
    en: "Demo S.p.A. approved instant payments in the mobile app. Now the project manager turns the decision into a plan.",
    it: "Demo S.p.A. ha approvato i bonifici istantanei nell'app mobile. Ora il project manager trasforma la decisione in un piano.",
  },
  points: {
    en: [
      "The project born from the approved request",
      "The plan, the milestones and the signals",
      "One work package per team or supplier",
      "From the work package to the team's epic and stories",
    ],
    it: [
      "Il progetto nato dalla richiesta approvata",
      "Il piano, le milestone e i semafori",
      "Un work package per team o fornitore",
      "Dal work package all'epic e alle story del team",
    ],
  },
  next: {
    en: "Next: team work, with boards, sprints and time.",
    it: "Poi: il lavoro dei team, con board, sprint e ore.",
  },
};

async function prepara(s: Studio) {
  const d = await progettoBonifici(s);
  // Il team dei pagamenti ha già cominciato: epic con tre story, due chiuse, così il progetto ha un avanzamento.
  const epic = await call<{ key: string; space_key: string }>(d.admin, "POST", `/api/v1/plan-items/${d.wpP.id}/epic`);
  const storie = s.t(
    ["Instant transfer endpoint", "Daily limit check", "Outcome message to the app"],
    ["Servizio di bonifico istantaneo", "Controllo del limite giornaliero", "Messaggio di esito verso l'app"],
  );
  const keys: string[] = [];
  for (const t of storie)
    keys.push(
      (
        await call<{ key: string }>(d.admin, "POST", `/api/v1/work/spaces/${epic.space_key}/items`, {
          type: "story",
          title: t,
          parent: epic.key,
          fields: { punti: 3 },
        })
      ).key,
    );
  for (const k of keys.slice(0, 2)) await chiudiStory(d.admin, k, d.memberAdmin);
  return {
    ...d,
    rilascio: d.T.rilascio,
    fornitore: s.t("Security test by the external supplier", "Penetration test del fornitore esterno"),
    nuovaStory: s.t("Transfer confirmation screen", "Schermata di conferma del bonifico"),
  };
}

film(F, async (s) => {
  const d = await prepara(s);
  await s.login("pmo", "/progetti");
  const page = s.page;
  // I giri precedenti della ripresa lasciano progetti annullati con lo stesso nome: si tolgono dalla vista (non dai dati) prima del cartello.
  await page
    .getByRole("table", { name: s.t("Projects", "Progetti") })
    .getByRole("row")
    .filter({ hasText: /Annullato|Prova esplora|Customer portal: e-signature|Portale clienti: firma/ })
    .evaluateAll((rows) => rows.forEach((r) => ((r as HTMLElement).style.display = "none")));
  await opening(s, F);
  const tab = (en: string, it: string) => page.getByRole("tab", { name: s.t(en, it), exact: true });

  await s.step(
    {
      en: "Davide Costa is the project manager. Once the sponsor approved the request, the project appeared in his list.",
      it: "Davide Costa è il project manager. Appena lo sponsor ha approvato la richiesta, il progetto è comparso nel suo elenco.",
    },
    async () => {
      await s.spot(page.getByRole("table", { name: s.t("Projects", "Progetti") }));
    },
  );
  await s.step(
    {
      en: "Each row carries a signal, the progress and the next milestone. He opens the new project.",
      it: "Ogni riga ha un semaforo, l'avanzamento e la prossima milestone. Apre il progetto nuovo.",
    },
    async () => {
      await s.click(page.locator(`a[href="/e/${d.key}"]`).first());
    },
  );
  await s.step(
    {
      en: "The overview tells him how the project stands: signal, progress, dates and what needs attention.",
      it: "La panoramica gli dice come sta il progetto: semaforo, avanzamento, date e cosa richiede attenzione.",
    },
    async () => {
      await s.scroll(430);
      await s.spot(page.getByTestId("semaforo"));
    },
  );
  await s.step(
    {
      en: "In the Plan tab he sees the phases and the work packages on a timeline, ready to be adjusted.",
      it: "Nella scheda Piano vede le fasi e i work package su una linea del tempo, pronti da aggiustare.",
    },
    async () => {
      await s.click(page.getByTestId("schede-gruppi").getByRole("button", { name: s.t("Plan", "Piano"), exact: true }));
      await s.scroll(200);
    },
  );
  await s.step(
    {
      en: "The bank wants a fixed release date. He adds the milestone for the mobile app 3.2.0 release.",
      it: "La banca vuole una data di rilascio fissa. Aggiunge la milestone del rilascio dell'app mobile 3.2.0.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: s.t("Add milestone", "Aggiungi milestone") }).nth(3));
      const f = page.getByRole("group", { name: s.t("Add milestone", "Aggiungi milestone") });
      await s.type(f.getByRole("textbox", { name: s.t("Title", "Titolo") }), d.rilascio);
      await s.click(f.getByLabel(s.t("Date", "Data")));
      await f.getByLabel(s.t("Date", "Data")).fill("2027-03-31");
      await s.click(f.getByRole("button", { name: s.t("Add", "Aggiungi"), exact: true }));
    },
  );
  await s.step(
    {
      en: "Now he splits the work into work packages. The Work packages tab lists them all.",
      it: "Ora divide il lavoro in work package. La scheda Work package li elenca tutti.",
    },
    async () => {
      await s.click(tab("Work packages", "Work package"));
      await s.scroll(520);
    },
  );
  await s.step(
    {
      en: "One work package for the mobile app team, one for the payments team: each has its own owner and dates.",
      it: "Un work package per il team dell'app mobile, uno per quello dei pagamenti: ognuno con responsabile e date.",
    },
    async () => {
      await s.spot(page.getByRole("table", { name: s.t("Project work packages", "Work package del progetto") }));
    },
  );
  await s.step(
    {
      en: "The security test will be done by an external supplier, so he adds a work package for it.",
      it: "Il test di sicurezza lo farà un fornitore esterno: aggiunge un work package apposta.",
    },
    async () => {
      const form = page.getByRole("form", { name: s.t("Add a work package", "Aggiungi un work package") });
      await s.type(form.getByRole("textbox"), d.fornitore);
      await s.click(form.getByRole("combobox"));
      await s.click(page.getByRole("option", { name: s.t("Supplier", "Fornitore"), exact: true }));
      await s.click(form.getByRole("button", { name: s.t("Add", "Aggiungi"), exact: true }));
    },
  );
  await s.step(
    {
      en: "The mobile app work package has no team at work yet. He follows its next step: involve the team.",
      it: "Il work package dell'app mobile non ha ancora il team al lavoro. Segue il prossimo passo: coinvolgere il team.",
    },
    async () => {
      const vai = page.getByRole("link", { name: s.t("Involve the team", "Coinvolgi il team") }).first();
      await vai.evaluate((e) => {
        (e as HTMLElement).style.display = "inline-block";
      });
      await s.click(vai);
    },
  );
  await s.step(
    { en: "He sends the work package to the mobile app team.", it: "Manda il work package al team dell'app mobile." },
    async () => {
      const propose = page.getByRole("button", { name: "Coinvolgi il team" }).first();
      await s.click(propose);
      await propose.waitFor({ state: "hidden" });
    },
  );
  await s.step(
    {
      en: "Now as Paolo Riva, who leads the mobile app team: he accepts the work package for his team.",
      it: "Ora come Paolo Riva, che guida il team dell'app mobile: accetta il work package per il suo team.",
    },
    async () => {
      await s.login("lead", `/e/${d.wpM.key}`);
      const accept = page.getByRole("button", { name: "Accetta il work package" });
      await s.click(accept);
      await accept.waitFor({ state: "hidden" });
    },
  );
  await s.step(
    {
      en: "Back as the project manager: accepting created the epic on the team's board. It is the next step.",
      it: "Di nuovo il project manager: l'accettazione ha creato l'epic sulla board del team. È il prossimo passo.",
    },
    async () => {
      await s.login("pmo", `/e/${d.key}?scheda=wp`);
      await s.scroll(520);
      // Il collegamento va a capo su due righe: lo si rende un blocco perché il clic cada sempre sul testo.
      await page
        .getByRole("link", { name: /^Work on the board|^Lavoro sulla board/ })
        .first()
        .evaluate((e) => {
          (e as HTMLElement).style.display = "inline-block";
        });
      await s.spot(page.getByRole("link", { name: /^Work on the board|^Lavoro sulla board/ }).first());
    },
  );
  await s.step(
    {
      en: "The work now continues on the team's board: he opens the epic and adds the first story.",
      it: "Il lavoro continua sulla board del team: apre l'epic e aggiunge la prima story.",
    },
    async () => {
      await s.click(page.getByRole("link", { name: /^Work on the board|^Lavoro sulla board/ }).first());
      await s.type(page.getByRole("textbox", { name: /^(Add|Aggiungi) story$/i }), d.nuovaStory);
      await s.click(page.getByRole("button", { name: /^(Add|Aggiungi) story$/i }));
    },
  );
  await s.step(
    {
      en: "A work package is accepted, so it is time to start the project's execution.",
      it: "Un work package è stato accettato: è il momento di avviare l'esecuzione del progetto.",
    },
    async () => {
      await s.login("pmo", `/e/${d.key}`);
      await s.click(page.getByRole("button", { name: "Avvia l'esecuzione" }));
      await s.click(page.getByRole("button", { name: /^(Confirm|Conferma)/ }));
    },
  );
  await s.step(
    {
      en: "From now on progress comes from the stories the teams close, and the signal tells him how it stands.",
      it: "Da ora l'avanzamento nasce dalle story che i team chiudono e il semaforo gli dice come sta andando.",
    },
    async () => {
      await s.scroll(430);
      await s.spot(page.getByTestId("semaforo"));
    },
  );
  await s.step(
    {
      en: "Phases, roles and the rules for projects are this organisation's own: you change them in Configuration.",
      it: "Fasi, ruoli e regole dei progetti sono quelli di questa organizzazione: si cambiano in Configurazione.",
    },
    async () => {
      await s.login("admin", "/configurazione/progetto");
      await s.spot(page.getByTestId("progetto-fasi"));
    },
  );
  await s.step(
    {
      en: "Check who signs each protected phase. One eligible signer may suffice, or everyone may be required.",
      it: "Controlla chi firma le fasi protette. Può bastare una persona abilitata o servire la firma di tutti.",
    },
    async () => {
      await s.spot(page.getByTestId("progetto-iter-project_gate"));
      await s.photo();
    },
  );
  await s.step(
    {
      en: "For continuity, give a step two eligible alternatives or arrange a time-limited delegation.",
      it: "Per coprire le assenze prevedi due firmatari alternativi o una delega a tempo.",
    },
    async () => {
      await s.click(page.getByTestId("progetto-approva-modifica"));
      await page.waitForURL(/chi-approva#/);
      await s.spot(page.locator(new URL(page.url()).hash).getByTestId("chi-approva-soglia").first());
    },
  );
  await s.step({
    en: "Independent review excludes contributors. Admin can always intervene with a recorded reason.",
    it: "La verifica indipendente esclude chi ha lavorato alla fase. Admin può sempre intervenire con motivazione.",
  });
});
