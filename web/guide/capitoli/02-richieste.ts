import { request, test, type APIRequestContext, type Locator } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import { PASSWORD } from "../../e2e/fixtures";

// Lascia spazio al campo del motivo tra i due selettori in Analisi.
test.use({ viewport: { width: 1600, height: 900 } });

const F: Film = {
  id: "02-richieste",
  chapter: 2,
  title: { en: "From request to approval", it: "Dalla richiesta all'approvazione" },
  intro: {
    en: "A bank wants instant payments in its mobile app. Follow the request from the first idea to the sponsor's yes.",
    it: "Una banca vuole i bonifici istantanei nella sua app. Segui la richiesta dall'idea al sì dello sponsor.",
  },
  points: {
    en: [
      "Submit a request from the portal",
      "Take it on and see where it stands",
      "Gather impacts and expert opinions",
      "Approval from the sponsor",
    ],
    it: [
      "Inviare una richiesta dal portale",
      "Prenderla in carico e capire a che punto è",
      "Raccogliere impatti e pareri dei team",
      "L'approvazione dello sponsor",
    ],
  },
  next: { en: "Next: portfolio and budget.", it: "Poi: portafoglio e budget." },
};

/** Porta un elemento a metà schermo, così la didascalia in basso non lo copre. */
const mid = (l: Locator) => l.evaluate((e) => e.scrollIntoView({ block: "center" }));

const BASE = process.env.E2E_URL || `http://e2e.localhost:${process.env.E2E_PORT || 8149}`;

/** Contesto API (fuori ripresa) come una persona dei dati di esempio. */
async function api(who: string): Promise<APIRequestContext> {
  const req = await request.newContext({ baseURL: BASE });
  const r = await req.post("/api/v1/auth/login", { data: { email: `${who}@demo.test`, password: PASSWORD } });
  if (!r.ok()) throw new Error(`accesso di ${who}: ${r.status()}`);
  const me = await r.json();
  const t = me.tenants.find((x: { slug: string }) => x.slug === "demo");
  if (t && me.active_tenant?.tenant_id !== t.tenant_id)
    await req.post("/api/v1/me/tenant", { data: { tenant_id: t.tenant_id } });
  return req;
}
async function call<T = any>(req: APIRequestContext, method: string, path: string, data?: unknown): Promise<T> {
  const r = await req.fetch(path, { method, data });
  const body = await r.text();
  if (!r.ok()) throw new Error(`${method} ${path}: ${r.status()} ${body.slice(0, 300)}`);
  return (body ? JSON.parse(body) : null) as T;
}
const go = (req: APIRequestContext, id: string, to: string) =>
  call(req, "POST", `/api/v1/elements/${id}/transitions`, { to, comment: "Passaggio della guida." });

/** Risposte plausibili per ogni domanda obbligatoria del questionario. */
function answersFor(v: any): Record<string, unknown> {
  const a: Record<string, unknown> = {};
  for (const s of v.template.sections)
    for (const q of s.questions) {
      if (!q.required || v.answers?.[q.key] !== undefined) continue;
      if (q.type === "yes_no") a[q.key] = false;
      else if (q.type === "text") a[q.key] = "Nessuna particolarità.";
      else if (q.type === "number") a[q.key] = 4;
      else if (q.type === "single") a[q.key] = q.options[0].value;
      else if (q.type === "multi") a[q.key] = [q.options[0].value];
    }
  return a;
}
const TEAM_USER: Record<string, string> = {
  Sicurezza: "sicurezza",
  Architetture: "architetture",
  "Privacy (DPO)": "dpo",
  Compliance: "compliance",
};

/** Il questionario compilato e inviato al team (fuori ripresa). */
async function sendReview(admin: APIRequestContext, key: string) {
  const v = await call(admin, "GET", `/api/v1/reviews/${key}`);
  await go(admin, v.element.id, "In compilazione").catch(() => {});
  await call(admin, "PUT", `/api/v1/reviews/${key}/answers`, { answers: answersFor(v) });
  await go(admin, v.element.id, "Inviata al team");
}
/** Il team prende in carico e dà parere favorevole (accettando le prescrizioni proposte, se ce ne sono). */
async function decideReview(team: APIRequestContext, key: string, note: string) {
  const v = await call(team, "GET", `/api/v1/reviews/${key}`);
  await go(team, v.element.id, "In esame");
  const w = await call(team, "GET", `/api/v1/reviews/${key}`);
  const open = w.prescriptions.filter((p: { status: string }) => p.status === "proposed");
  for (const p of open)
    await call(team, "PATCH", `/api/v1/reviews/${key}/prescriptions/${p.id}`, { status: "accepted" });
  await call(team, "POST", `/api/v1/reviews/${key}/decision`, {
    outcome: open.length ? "favorevole_con_prescrizioni" : "favorevole",
    note,
  });
}

film(F, async (s) => {
  s.page.setDefaultTimeout(20_000);
  // Un po' di spazio in fondo alla pagina: ciò che si mostra può salire sopra la didascalia.
  await s.page.addInitScript(() => {
    document.addEventListener("DOMContentLoaded", () => {
      const st = document.createElement("style");
      st.textContent = "main::after{content:'';display:block;height:260px}";
      document.head.append(st);
    });
  });
  const title = s.t("Instant payments in the mobile app", "Bonifici istantanei nell'app mobile");
  const why = s.t(
    "Our customers ask for instant transfers every week and our main competitors already offer them. We are losing younger customers.",
    "I clienti ci chiedono ogni settimana i bonifici istantanei e i principali concorrenti li hanno già. Stiamo perdendo i clienti più giovani.",
  );
  const tick = () => new Promise((r) => setTimeout(r, 250));
  let key = "";
  let reqId = "";
  let secKey = "";

  // ---- Luca, dal portale
  await s.login("richiedente", "/portale");
  await opening(s, F);
  await s.step(
    {
      en: "Luca Neri works in retail banking. Customers keep asking for instant transfers, so he opens the request portal.",
      it: "Luca Neri lavora nella banca al dettaglio. I clienti chiedono i bonifici istantanei: apre il portale delle richieste.",
    },
    async () => {
      await s.spot(s.page.getByRole("link", { name: s.t("New request", "Nuova richiesta"), exact: true }).first());
    },
  );
  await s.step(
    {
      en: "He starts a new request. The portal asks only what the demand team needs to get going.",
      it: "Avvia una nuova richiesta. Il portale chiede solo ciò che serve al team domanda per cominciare.",
    },
    async () => {
      await s.click(s.page.getByRole("link", { name: s.t("New request", "Nuova richiesta"), exact: true }).first());
      await s.click(s.page.locator('a[href="/portale/nuova?tipo=business_request"]').first());
      const again = s.page.getByRole("button", { name: s.t("Start a new request", "Inizia una richiesta nuova") });
      const cosa = s.page.getByRole("heading", { name: s.t("What you need", "Cosa ti serve"), level: 2 });
      await again.or(cosa).first().waitFor();
      if (await again.isVisible()) await s.click(again);
    },
  );
  await s.step(
    {
      en: "A title, and the reason: customers ask for it and competitors already have it.",
      it: "Un titolo e il motivo: lo chiedono i clienti e la concorrenza ce l'ha già.",
    },
    async () => {
      await s.type(
        s.page.getByRole("textbox", { name: s.t(/In one line, what do you need/, /In una riga, cosa ti serve/) }),
        title,
      );
      await s.type(s.page.getByRole("textbox", { name: s.t(/Tell us what you need/, /Raccontaci il bisogno/) }), why);
    },
  );
  await s.step(
    {
      en: "He says which unit is asking, and checks the summary before sending.",
      it: "Indica quale unità chiede e controlla il riepilogo prima di inviare.",
    },
    async () => {
      const next = s.page.getByRole("button", { name: s.t("Next", "Avanti") });
      await s.click(next);
      const unita = s.page.getByRole("combobox", { name: s.t(/Which unit is it for/, /Per quale unità/) });
      await unita.waitFor();
      await s.click(unita);
      await s.click(s.page.getByRole("option", { name: "Commerciale", exact: true }));
      await s.click(next);
      const altri = s.page.getByRole("heading", { name: s.t("More details", "Altri dettagli"), level: 2 });
      const controlla = s.page.getByRole("heading", { name: s.t("Review and send", "Controlla e invia"), level: 2 });
      await altri.or(controlla).first().waitFor();
      if (await altri.isVisible()) await s.click(next);
      await controlla.waitFor();
    },
  );
  await s.step(
    {
      en: "He sends it. The request gets a number and Luca can follow it from his portal.",
      it: "La invia. La richiesta riceve un numero e Luca la segue dal suo portale.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: /^(Send request|Invia la richiesta)/ }).first());
      await s.page
        .getByRole("button", { name: s.t("Send anyway", "Invia lo stesso") })
        .click({ timeout: 1500 })
        .catch(() => undefined);
      await s.page.waitForURL(/\/portale\/richieste\/DEM-\d+/);
      key = /DEM-\d+/.exec(s.page.url())![0];
    },
  );

  // ---- Sara, il demand manager
  const dm = await api("dm");
  const admin = await api("admin");
  reqId = (await call(dm, "GET", `/api/v1/elements/${key}`)).element.id;
  await s.login("dm", "/da-fare");
  const expand = async () => {
    const more = s.page.getByRole("button", { name: /^(Mostra tutte|Show all) \(/ });
    await s.page.waitForLoadState("networkidle");
    for (let n = 0; n < 8 && (await more.count()); n++) await s.click(more.first());
  };
  const card = s.page.getByRole("listitem", { name: key, exact: true });
  await s.step(
    {
      en: "Now as Sara Villa, the demand manager. The new request is waiting in her To do list.",
      it: "Ora Sara Villa, demand manager. La nuova richiesta aspetta nella sua lista «Da fare».",
    },
    async () => {
      if (!(await card.isVisible())) await expand();
      await s.spot(card);
    },
  );
  await s.step(
    {
      en: "She takes it on. This is triage: from now on the request has someone looking after it.",
      it: "La prende in carico. È il triage: da ora la richiesta ha qualcuno che la segue.",
    },
    async () => {
      await s.click(card.getByRole("button", { name: "Prendi in carico", exact: true }));
      await s.click(s.page.getByTestId("dafare-fatto").getByRole("link", { name: new RegExp(`${key}`) }));
    },
  );
  await s.step(
    {
      en: "The phases run across the top of the request. «What do I do now» says what is up to her.",
      it: "Le fasi scorrono in alto nella richiesta. «Cosa faccio adesso» dice che cosa tocca a lei.",
    },
    async () => {
      await s.spot(s.page.getByRole("region", { name: s.t("Path", "Percorso"), exact: true }));
    },
  );

  await s.step(
    {
      en: "She starts the assessment: from here the teams can be asked for their view.",
      it: "Avvia la valutazione: da qui si possono chiedere i pareri ai team.",
    },
    async () => {
      await s.page.evaluate(() => window.scrollTo(0, 0));
      await s.click(s.page.getByRole("button", { name: "Avvia la valutazione" }));
      await s.page.getByRole("button", { name: "Passa alla prioritizzazione" }).waitFor();
    },
  );
  const apps = (await call(dm, "GET", "/api/v1/architecture/applications?q=")).items as { id: string; code: string }[];
  await s.step(
    {
      en: "Sara checks the affected areas. The mobile app needs a change.",
      it: "Sara verifica le aree coinvolte. L’app mobile richiede una modifica.",
    },
    async () => {
      const tab = s.page.getByRole("tab", { name: s.t("Analysis", "Analisi") });
      const addBtn = s.page.getByRole("button", {
        name: s.t("Add an impact on another application", "Aggiungi un impatto su un'altra applicazione"),
      });
      await s.click(tab);
      await addBtn.waitFor({ timeout: 4000 }).catch(() => tab.click());
      await s.click(addBtn);
      await s.click(s.page.getByRole("combobox", { name: s.t("Application", "Applicazione") }));
      await s.type(s.page.getByRole("combobox", { name: /^(Cerca|Search)/ }), "mobile");
      await s.click(s.page.getByRole("option", { name: /App mobile clienti/ }));
    },
  );
  const kind = s.page.getByRole("combobox", { name: s.t("Kind of change", "Tipo di modifica") });
  await s.step(
    {
      en: "A check alone creates no work package. Record the reason when choosing Verification only.",
      it: "«Solo verifica» richiede un motivo. La verifica resta nella richiesta e non crea un work package.",
    },
    async () => {
      await s.click(kind);
      await s.click(s.page.getByRole("option", { name: s.t("Verification only", "Solo verifica"), exact: true }));
      const why = s.page.getByText(s.t("Reason or check required", "Motivo o verifica richiesta"), { exact: true });
      await mid(why);
      await s.spot(why);
      await s.photo("-perimetro");
    },
  );
  await s.step(
    {
      en: "Here the team must change the app. Sara chooses change so the work can enter the plan.",
      it: "Qui il team deve intervenire sull’app. Sara sceglie «modifica» per includere il lavoro nel piano.",
    },
    async () => {
      await s.click(kind);
      await s.click(s.page.getByRole("option", { name: s.t("change", "modifica"), exact: true }));

      const [opened] = await Promise.all([
        s.page.waitForResponse(
          (response) => response.request().method() === "POST" && response.url().endsWith("/impacts"),
        ),
        s.click(s.page.getByRole("button", { name: s.t("Open impact", "Apri impatto") })),
      ]);
      if (!opened.ok()) throw new Error("Apertura impatto non riuscita (" + opened.status() + ")");
      const impacts = s.page.getByRole("table").filter({ hasText: "App mobile clienti" }).first();
      // Se la scheda mostra ancora i dati precedenti, rileggi la richiesta senza reinviarla.
      await impacts.waitFor({ timeout: 3500 }).catch(async () => {
        await s.page.reload();
        await s.page.getByRole("tab", { name: s.t("Analysis", "Analisi") }).click();
        await impacts.waitFor();
      });
      await mid(impacts);
    },
  );
  await call(dm, "POST", `/api/v1/demand/requests/${reqId}/impacts`, {
    application_id: apps.find((a) => a.code === "PAY")!.id,
    change_kind: "change",
  });
  await s.step(
    {
      en: "The payments module changes too. Each change goes to the team responsible for that application.",
      it: "Cambia anche il modulo pagamenti. Entrambi gli interventi vanno ai team di riferimento.",
    },
    async () => {
      await s.page.reload();
      await s.page.getByRole("tab", { name: s.t("Analysis", "Analisi") }).click();
      const tb = s.page.getByRole("table").first();
      await tb.evaluate((e) => e.scrollIntoView({ block: "center" }));
      await s.spot(tb);
    },
  );
  await s.step(
    {
      en: "In this organisation each change starts security and architecture reviews.",
      it: "In questa organizzazione ogni intervento apre le valutazioni di sicurezza e architettura.",
    },
    async () => {
      await s.click(s.page.getByRole("tab", { name: s.t("Team reviews", "Valutazioni") }));
      const list = s.page.getByRole("listitem").filter({ hasText: "Security review" }).first();
      await list.evaluate((e) => e.scrollIntoView({ block: "start" }));
      await s.page.evaluate(() => window.scrollBy(0, -110));
      await s.spot(s.page.getByRole("list").filter({ has: list }).last());
    },
  );

  // Il questionario della security review del modulo pagamenti è compilato e inviato al team (fuori ripresa).
  const rv = await call(dm, "GET", `/api/v1/elements/${reqId}/reviews`);
  const items = rv.items.filter((i: { superseded?: boolean }) => !i.superseded) as {
    key: string;
    type_name: string;
    application: string | null;
    team: string;
    mandatory: boolean;
  }[];
  secKey = items.find((i) => i.type_name === "Security review" && i.application === "Modulo pagamenti")!.key;
  await sendReview(admin, secKey);
  const sec = await api("sicurezza");
  await s.login("sicurezza", `/valutazioni/${secKey}`);
  await s.step(
    {
      en: "Now as the security team. The questionnaire for the payments module is filled in and waiting for them.",
      it: "Ora il team sicurezza. Il questionario sul modulo pagamenti è compilato e li aspetta.",
    },
    async () => {
      await s.spot(s.page.getByRole("heading", { level: 1 }));
    },
  );
  await s.step(
    {
      en: "They take it on, accept the prescription the answers suggest, and record a favourable opinion.",
      it: "La prendono in carico, accettano la prescrizione suggerita dalle risposte e registrano un parere favorevole.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: "Prendi in carico" }));
      const accept = s.page.getByRole("button", { name: s.t("Accept", "Accetta") }).first();
      await accept.waitFor();
      await mid(accept);
      await s.click(accept);
      await s.click(
        s.page
          .getByRole("radiogroup", { name: s.t("Outcome", "Esito") })
          .getByRole("radio", { name: "Favorevole con prescrizioni" }),
      );
      await s.type(
        s.page.getByLabel(s.t("Reason", "Motivazione")),
        s.t("Fine, as long as data is encrypted at rest.", "Va bene, a patto che i dati siano cifrati a riposo."),
      );
      const rec = s.page.getByRole("button", { name: s.t("Record the outcome", "Registra l'esito") });
      await mid(rec);
      await s.click(rec);
    },
  );

  // Gli altri pareri, le stime dei team, la stima di costo, il piano di rilascio e il budget (fuori ripresa).
  await s.step(
    {
      en: "The other opinions come in and the teams estimate their work. Sara names the sponsor and adds the cost estimate.",
      it: "Arrivano gli altri pareri e i team stimano il lavoro. Sara indica lo sponsor e aggiunge la stima di costo.",
    },
    async () => {
      for (const it of items) {
        if (it.key === secKey) continue;
        await sendReview(admin, it.key);
        await decideReview(await api(TEAM_USER[it.team]), it.key, "Parere dato nella guida.");
      }
      const an = await call(dm, "GET", `/api/v1/elements/${key}/percorso`);
      for (const im of an.impacts as { key: string }[]) {
        const d = await call(admin, "GET", `/api/v1/elements/${im.key}`);
        await go(admin, d.impact.id ?? d.element.id, "In analisi");
        await call(admin, "PATCH", `/api/v1/impacts/${d.impact?.id ?? d.element.id}`, { estimate_effort_days: 25 });
        await go(admin, d.impact.id ?? d.element.id, "Stimato");
      }
      const marta = ((await call(dm, "GET", "/api/v1/members")).items as { id: string; display_name: string }[]).find(
        (m) => m.display_name === "Marta Ferri",
      )!.id;
      await call(dm, "PUT", `/api/v1/elements/${key}/stakeholders/sponsor`, {
        reason: "Sponsor indicato dal demand manager",
        member_id: marta,
      });
      await call(dm, "PATCH", `/api/v1/demand/requests/${reqId}`, {
        estimate_low_cents: 3_500_000,
        estimate_high_cents: 4_500_000,
      });
      await go(dm, reqId, "Prioritizzazione");
      const el = await call(dm, "GET", `/api/v1/elements/${reqId}`);
      await call(dm, "PATCH", `/api/v1/elements/${reqId}`, {
        version: el.element.version,
        fields: { piano_rilascio: "https://intranet.example.com/rilasci/bonifici-istantanei" },
      });
      // Budget approvato per la richiesta (nel processo di partenza serve prima dell'approvazione).
      const ov = await call(admin, "GET", "/api/v1/finance/overview");
      let fy = ov.fiscal_years.find((f: { status: string }) => f.status === "open")?.id as string | undefined;
      if (!fy)
        fy = (
          await call(admin, "POST", "/api/v1/finance/fiscal-years", {
            name: "Guide 2026",
            start_date: "2026-01-01",
            end_date: "2026-12-31",
          })
        ).id;
      const cat = (ov.categories.find((c: { code: string }) => c.code === "CONS") ?? ov.categories[0]).id;
      const b = await call(admin, "POST", "/api/v1/finance/budgets", {
        element: key,
        fiscal_year_id: fy,
        note: "Budget della guida",
        lines: [{ cost_category_id: cat, amount_cents: 4_500_000 }],
      });
      const sent = await call(admin, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
      if (sent.status !== "approved") {
        const sp = await api("sponsor");
        const d = await call(sp, "GET", `/api/v1/elements/${key}`);
        const step = d.approvals
          .find((r: { status: string; subject?: string }) => r.status === "pending" && r.subject === "budget")
          ?.steps.find((x: { can_decide: boolean }) => x.can_decide);
        await call(sp, "POST", `/api/v1/approvals/steps/${step.id}/decision`, { decision: "approved" });
        await sp.dispose();
      }
      await s.login("dm", `/e/${key}`);
    },
  );
  await s.step(
    {
      en: "Everything is in place: reviews closed, impacts estimated, cost and budget set. Sara asks for approval.",
      it: "Tutto è a posto: pareri chiusi, impatti stimati, costo e budget definiti. Sara chiede l'approvazione.",
    },
    async () => {
      const ask = s.page.getByRole("button", { name: /Chiedi l'approvazione/ });
      await s.click(ask);
      await ask.waitFor({ state: "hidden" });
    },
  );

  // ---- Marta, lo sponsor
  await s.login("sponsor", "/da-fare");
  const sc = s.page.getByRole("listitem", { name: key, exact: true });
  await s.step(
    {
      en: "Now as Marta Ferri, the sponsor. The decision is in her To do list, with amount and ranking next to it.",
      it: "Ora Marta Ferri, lo sponsor. La decisione è nella sua lista «Da fare», con importo e posizione accanto.",
    },
    async () => {
      if (!(await sc.isVisible())) await expand();
      await sc.evaluate((e) => e.scrollIntoView({ block: "center" }));
      await s.spot(sc);
    },
  );
  await s.step(
    {
      en: "She approves, with a short note. The request moves on to planning.",
      it: "Approva, con una breve nota. La richiesta passa alla pianificazione.",
    },
    async () => {
      await s.click(sc.getByRole("button", { name: s.t("Approve", "Approva"), exact: true }));
      await mid(sc);
      await s.type(
        sc.getByRole("textbox"),
        s.t("Go ahead: it is a priority for this year.", "Via libera: è una priorità di quest'anno."),
      );
      const send = sc.getByRole("button", { name: s.t("Send", "Invia"), exact: true });
      const decision = s.page.waitForResponse(
        (response) => response.url().endsWith("/decision") && response.request().method() === "POST",
      );
      await s.click(send);
      if (!(await decision).ok()) throw new Error("Decisione non registrata");
      await send.waitFor({ state: "hidden" });
    },
  );
  await s.step(
    {
      en: "Back in the Business portal, Luca follows the project from his original request.",
      it: "Luca torna nel portale Business e segue il progetto dalla richiesta iniziale.",
    },
    async () => {
      await s.login("richiedente", `/portale/richieste/${key}`);
      const project = s.page.getByTestId("portale-progetto");
      await mid(project);
      await s.spot(project);
      await s.photo();
    },
  );
  await s.step({
    en: "Phases, fields and approvers are this organisation's own: you change them in Configuration.",
    it: "Fasi, campi e chi approva sono quelli di questa organizzazione: si cambiano in Configurazione.",
  });
  void tick;
});
