import { request, type APIRequestContext, type Locator } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import { PASSWORD } from "../../e2e/fixtures";

const F: Film = {
  id: "01-primo-sguardo",
  chapter: 1,
  title: { en: "A first look at Regia", it: "Primo sguardo a Regia" },
  intro: {
    en: "Day one for Sara, a demand manager, and Anna, a developer. Where things are, and how everything connects.",
    it: "Primo giorno per Sara, demand manager, e per Anna, sviluppatrice. Dove stanno le cose e come tutto si collega.",
  },
  points: {
    en: [
      "To do: your starting point",
      "The menu, search and «+ Create»",
      "One item: phases, people and links",
      "Help, notifications, theme and language",
    ],
    it: [
      "«Da fare»: il punto di partenza",
      "Il menu, la ricerca e «+ Crea»",
      "Un elemento: fasi, persone e collegamenti",
      "Aiuto, notifiche, tema e lingua",
    ],
  },
  next: { en: "Next: from request to approval.", it: "Poi: dalla richiesta all'approvazione." },
};

const BASE = process.env.E2E_URL || `http://e2e.localhost:${process.env.E2E_PORT || 8149}`;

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

/** Porta un elemento a metà schermo, così la didascalia in basso non lo copre. */
const mid = (l: Locator) => l.evaluate((e) => e.scrollIntoView({ block: "center" }));

/**
 * Prepara, fuori ripresa, la storia dei bonifici istantanei: una richiesta approvata che ha già il suo progetto,
 * un work package del team Mobile con la sua epic e una story assegnata ad Anna Moretti.
 */
async function prepare(title: string) {
  const admin = await api("admin");
  const dm = await api("dm");
  const sp = await api("sponsor");
  const members = (await call(admin, "GET", "/api/v1/members")).items as { id: string; display_name: string }[];
  const id = (n: string) => members.find((m) => m.display_name === n)!.id;
  const units = (await call(admin, "GET", "/api/v1/org/units")).items as { id: string; name: string }[];
  const req = await call(admin, "POST", "/api/v1/demand/requests", {
    title,
    description: "I clienti chiedono ogni settimana i bonifici istantanei e i concorrenti li hanno già.",
    requesting_unit_id: (units.find((u) => u.name === "Commerciale") ?? units[0]).id,
    sponsor_id: id("Marta Ferri"),
    fields: { urgenza: "Media" },
  });
  const go = (c: APIRequestContext, to: string) =>
    call(c, "POST", `/api/v1/elements/${req.id}/transitions`, { to, comment: "Passaggio della guida." });
  for (const to of ["Inviata", "Triage", "Valutazione"]) await go(admin, to);
  await call(dm, "PATCH", `/api/v1/demand/requests/${req.id}`, {
    estimate_low_cents: 3_500_000,
    estimate_high_cents: 4_500_000,
  });
  await go(dm, "Prioritizzazione");
  const el = await call(dm, "GET", `/api/v1/elements/${req.id}`);
  await call(dm, "PATCH", `/api/v1/elements/${req.id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/rilasci/bonifici-istantanei" },
  });
  // Il budget sta nell'esercizio 2027 (in pianificazione): quello 2026 è quasi pieno per i dati degli altri capitoli.
  const ov = await call(admin, "GET", "/api/v1/finance/overview");
  const fy = (ov.fiscal_years.find((f: { name: string }) => f.name === "2027") ?? ov.fiscal_years[0]).id;
  const cat = (ov.categories.find((c: { code: string }) => c.code === "CONS") ?? ov.categories[0]).id;
  const b = await call(admin, "POST", "/api/v1/finance/budgets", {
    element: req.key,
    fiscal_year_id: fy,
    note: "Budget della guida",
    lines: [{ cost_category_id: cat, amount_cents: 4_500_000 }],
  });
  const sent = await call(admin, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
  const decide = async (subject?: string) => {
    const d = await call(sp, "GET", `/api/v1/elements/${req.key}`);
    const step = d.approvals
      .find((r: { status: string; subject?: string }) => r.status === "pending" && (!subject || r.subject === subject))
      ?.steps.find((x: { can_decide: boolean }) => x.can_decide);
    await call(sp, "POST", `/api/v1/approvals/steps/${step.id}/decision`, { decision: "approved" });
  };
  if (sent.status !== "approved") await decide("budget");
  await go(dm, "Approvazione");
  await decide();
  // Il progetto nasce con l'approvazione; se non c'è lo si crea.
  const prj = (await call(dm, "POST", `/api/v1/demand/requests/${req.key}/project`, { manager_id: id("Davide Costa") }))
    .project as { key: string };
  // Il progetto nasce senza PM né referente di business: li indica la PMO, così il progetto non risulta ambra.
  for (const [role, who] of [
    ["project_manager", "Paolo Riva"],
    ["business_owner", "Luca Neri"],
  ] as const) {
    const m = members.find((x) => x.display_name === who);
    if (m)
      await call(admin, "PUT", `/api/v1/elements/${prj.key}/stakeholders/${role}`, {
        reason: "Indicato dalla PMO",
        member_id: m.id,
      });
  }
  const teams = (await call(admin, "GET", "/api/v1/work/teams")).items as {
    id: string;
    name: string;
    space_key: string;
  }[];
  const team = teams.find((t) => t.name === "Mobile")!;
  const wp = await call(admin, "POST", `/api/v1/projects/${prj.key}/items`, {
    kind: "work_package",
    title: "App mobile clienti: bonifico istantaneo",
    delivery_mode: "agile",
    team_id: team.id,
  });
  await call(admin, "POST", `/api/v1/elements/${wp.id}/transitions`, { to: "Proposto" });
  await call(admin, "POST", `/api/v1/elements/${wp.id}/transitions`, { to: "Accettato" });
  const epic = (await call(admin, "GET", `/api/v1/plan-items/${wp.key}`)).epics[0].key as string;
  const story = await call(admin, "POST", `/api/v1/work/spaces/${epic.split("-")[0]}/items`, {
    type: "story",
    title: "Conferma del bonifico istantaneo",
    parent: epic,
  });
  await call(admin, "PUT", `/api/v1/work/elements/${story.key}/assignee`, { member_id: id("Anna Moretti") });
  for (const c of [admin, dm, sp]) await c.dispose();
  return { request: req.key as string, project: prj.key, wp: wp.key as string, epic, story: story.key as string };
}

film(F, async (s) => {
  s.page.setDefaultTimeout(20_000);
  // Un po' di spazio in fondo alla pagina: ciò che si mostra può salire sopra la didascalia.
  await s.page.addInitScript(() => {
    document.addEventListener("DOMContentLoaded", () => {
      const st = document.createElement("style");
      st.textContent = "main::after{content:'';display:block;height:240px}";
      document.head.append(st);
    });
  });
  const title = s.t("Instant payments in the mobile app", "Bonifici istantanei nell'app mobile");
  // GUIDE_DATI=richiesta,progetto,wp,epic,story riusa dati già pronti (solo per le prove).
  const re = process.env.GUIDE_DATI?.split(",");
  const d = re ? { request: re[0], project: re[1], wp: re[2], epic: re[3], story: re[4] } : await prepare(title);
  if (!re) console.log("DATI", [d.request, d.project, d.wp, d.epic, d.story].join(","));
  const nav = s.page.getByRole("navigation", { name: s.t("Main navigation", "Navigazione principale") });
  const palette = () => s.page.getByRole("dialog", { name: s.t("Command palette", "Palette dei comandi") });

  // ---- Sara, demand manager
  await s.login("dm", "/da-fare");
  await opening(s, F);
  await s.step(
    {
      en: "Sara Villa is a demand manager. Regia opens on To do, and a box says who Regia thinks she is.",
      it: "Sara Villa è demand manager. Regia si apre su «Da fare» e un riquadro dice chi è lei per Regia.",
    },
    async () => {
      await s.click(s.page.getByTestId("chi-sei"));
      await s.spot(s.page.getByTestId("chi-sei"));
    },
  );
  await s.step(
    {
      en: "Where to start suggests up to three priorities. Open the explanation to see what comes first.",
      it: "«Da dove iniziare» propone fino a tre priorità. Apri la spiegazione per capire cosa viene prima.",
    },
    async () => {
      const focus = s.page.getByRole("complementary", { name: s.t("Where to start", "Da dove iniziare") });
      await s.click(focus.locator("summary"));
      await mid(focus);
      await s.spot(focus);
    },
  );
  await s.step(
    {
      en: "Below, what is waiting for her: each card says what, since when, and has the button to do it.",
      it: "Sotto, ciò che aspetta lei: ogni scheda dice che cosa, da quando, e ha il pulsante per farlo.",
    },
    async () => {
      const first = s.page
        .getByRole("listitem")
        .filter({ has: s.page.locator("button:not([disabled])", { hasText: "Prendi in carico" }) })
        .first();
      await mid(first);
      await s.spot(first);
    },
  );
  await s.step(
    {
      en: "Open global search with Ctrl+K or ⌘K. Sara enters the request key.",
      it: "Ctrl+K o ⌘K apre la ricerca globale. Sara digita il codice della richiesta.",
    },
    async () => {
      await s.page.evaluate(() => window.scrollTo(0, 0));
      await s.click(s.page.getByRole("button", { name: /Search all of Regia|Cerca in tutta Regia/ }).first());
      await s.type(palette().getByRole("combobox"), d.request);
      await palette()
        .getByRole("option", { name: new RegExp(d.request) })
        .first()
        .waitFor();
      await s.spot(
        palette()
          .getByRole("option", { name: new RegExp(d.request) })
          .first(),
      );
    },
  );
  await s.step(
    {
      en: "Open results and filters to narrow the search to content you can access in this organisation.",
      it: "Apri risultati e filtri per restringere la ricerca ai contenuti che puoi vedere in questa organizzazione.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: /Open results and filters|Apri risultati e filtri/ }));
      await s.page.waitForURL(/\/cerca/);
      await s.page.getByRole("link", { name: title, exact: true }).first().waitFor();
      await s.spot(s.page.locator("main").getByRole("combobox").first());
      await s.photo();
    },
  );
  await s.step(
    {
      en: "The request opens. Its phases run across the top: today it is in Pianificazione, and a project was born.",
      it: "Si apre la richiesta. In alto le sue fasi: oggi è in Pianificazione ed è già nato un progetto.",
    },
    async () => {
      await s.click(s.page.getByRole("link", { name: title, exact: true }).first());
      await s.page.waitForURL(new RegExp(`/e/${d.request}`));
      await s.settle();
      await s.spot(s.page.getByRole("region", { name: s.t("Path", "Percorso"), exact: true }));
    },
  );
  await s.step(
    {
      en: "«What do I do now» says what is up to you. Here nothing is: the next step belongs to the PMO.",
      it: "«Cosa faccio adesso» dice che cosa tocca a te. Qui niente: il passo successivo spetta alla PMO.",
    },
    async () => {
      await s.spot(s.page.getByRole("region", { name: s.t("What do I do now", "Cosa faccio adesso") }));
    },
  );
  await s.step(
    {
      en: "On the right, People and roles: who is the sponsor, who follows the request, which group is behind it.",
      it: "A destra, Persone e ruoli: chi è lo sponsor, chi segue la richiesta, quale gruppo c'è dietro.",
    },
    async () => {
      const people = s.page.getByRole("complementary").getByText(s.t("People and roles", "Persone e ruoli")).first();
      await mid(people);
      await s.spot(people.locator("xpath=ancestor::details[1]"));
    },
  );

  // ---- Marta, sponsor: un menu più corto
  await s.login("sponsor", "/da-fare");
  await s.step(
    {
      en: "Marta Ferri signs as sponsor. Her menu reflects her roles.",
      it: "Marta Ferri firma come sponsor. Il suo menu riflette i ruoli che ricopre.",
    },
    async () => {
      await s.spot(nav);
    },
  );
  await s.step(
    {
      en: "Everything else is one click away: «Show the whole menu». Hidden pages stay reachable through search.",
      it: "Il resto è a un clic: «Mostra tutto il menu». Le pagine nascoste si raggiungono comunque con la ricerca.",
    },
    async () => {
      const all = nav.getByTestId("menu-mostra-tutto");
      await all.scrollIntoViewIfNeeded();
      await s.click(all);
      await s.spot(nav);
      await s.click(nav.getByTestId("menu-mostra-tutto"));
    },
  );

  // ---- Anna, sviluppatrice
  await s.login("dev", "/da-fare");
  await s.step(
    {
      en: "Now Anna Moretti, a developer. Same page, different person: Regia shows her own roles and her team's work.",
      it: "Ora Anna Moretti, sviluppatrice. Stessa pagina, persona diversa: Regia mostra i suoi ruoli e il lavoro del suo team.",
    },
    async () => {
      await s.click(s.page.getByTestId("chi-sei"));
      await s.spot(s.page.getByTestId("chi-sei"));
    },
  );
  await s.step(
    {
      en: "She has a story assigned. She presses ⌘K and types its key to jump straight to it.",
      it: "Ha una story assegnata. Preme ⌘K e scrive la chiave per andarci subito.",
    },
    async () => {
      await s.page.evaluate(() => window.scrollTo(0, 0));
      await s.click(s.page.getByRole("button", { name: /Search all of Regia|Cerca in tutta Regia/ }).first());
      await s.type(palette().getByRole("combobox"), d.story);
      await palette()
        .getByRole("option", { name: new RegExp(d.story) })
        .first()
        .waitFor();
      await s.press("Enter");
      await s.page.waitForURL(new RegExp(`/e/${d.story}`));
      await s.settle();
    },
  );
  await s.step(
    {
      en: "The story has its own phases and its assignee. The same layout holds for requests, projects, epics and more.",
      it: "La story ha le sue fasi e il suo assegnatario. Lo stesso schema vale per richieste, progetti, epic e altro.",
    },
    async () => {
      await s.spot(s.page.getByRole("heading", { level: 1 }));
    },
  );
  await s.step(
    {
      en: "In Links, everything this story is tied to: here, the epic it belongs to.",
      it: "In «Collegamenti» sta tutto ciò a cui la story è legata: qui, l'epic a cui appartiene.",
    },
    async () => {
      const links = s.page.getByRole("complementary").getByText(s.t("Links", "Collegamenti")).first();
      await mid(links);
      const box = links.locator("xpath=ancestor::details[1]");
      if (!(await box.evaluate((e) => (e as HTMLDetailsElement).open))) await s.click(box.locator("summary"));
      await s.spot(box);
    },
  );
  await s.step(
    {
      en: "The epic names the work package and links back to the project.",
      it: "Dalla story apre l’epic, che indica il work package e rimanda al progetto.",
    },
    async () => {
      for (const [key, pause] of [
        [d.epic, 900],
        [d.project, 1200],
      ] as const) {
        await s.click(s.page.getByRole("link", { name: new RegExp(`^${key}`) }).first());
        await s.page.waitForURL(new RegExp(`/e/${key}`));
        await s.settle();
        await s.pause(pause);
      }
    },
  );
  await s.step(
    {
      en: "From the project she reaches the request that started it all: the whole chain is one click apart.",
      it: "Dal progetto arriva alla richiesta da cui è partito tutto: l'intera catena è a un clic di distanza.",
    },
    async () => {
      const link = s.page.getByRole("link", { name: new RegExp(`^${d.request}`) }).first();
      await s.click(link);
      await s.page.waitForURL(new RegExp(`/e/${d.request}`));
      await s.settle();
    },
  );
  await s.step(
    {
      en: "To start something new there is «+ Create»: a request, a story, a task or a bug. She won't create one now.",
      it: "Per iniziare qualcosa di nuovo c'è «+ Crea»: una richiesta, una story, un task o un bug. Ora non ne crea.",
    },
    async () => {
      await s.click(s.page.getByRole("button", { name: /^\+ (Create|Crea)/ }));
      await s.spot(s.page.getByRole("dialog", { name: s.t("Create", "Crea") }));
    },
  );
  await s.step(
    {
      en: "Activity collects the notices around her: mentions, decisions, things to read. The bell counts what is in To do.",
      it: "«Attività» raccoglie gli avvisi che la riguardano: menzioni, decisioni, cose da leggere. La campanella conta il «Da fare».",
    },
    async () => {
      await s.press("Escape");
      await s.click(nav.getByRole("link", { name: new RegExp(`^${s.t("Activity", "Attività")}`) }).first());
      await s.page.waitForURL(/\/notifiche/);
      await s.settle();
      await s.spot(s.page.getByRole("heading", { level: 1 }));
    },
  );
  await s.step(
    {
      en: "Lost? «How Regia works» tells the story of a request in a few steps, with a real example.",
      it: "Persi? «Come funziona Regia» racconta in pochi passi la storia di una richiesta, con un esempio vero.",
    },
    async () => {
      await s.page.goto("/da-fare");
      await s.settle();
      if ((await s.page.getByTestId("chi-sei").getAttribute("aria-expanded")) === "false")
        await s.click(s.page.getByTestId("chi-sei"));
      await s.click(
        s.page.getByTestId("chi-sei").getByRole("button", { name: s.t("How Regia works", "Come funziona Regia") }),
      );
      await s.spot(s.page.getByTestId("visita-guidata"));
    },
  );
  await s.step(
    {
      en: "At the bottom of the menu the theme: light, dark, or like the system. Here is dark, then back to light.",
      it: "In fondo al menu c'è il tema: chiaro, scuro o come il sistema. Ecco lo scuro, poi di nuovo il chiaro.",
    },
    async () => {
      await s.click(s.page.getByTestId("visita-guidata").getByRole("button", { name: s.t("Exit", "Esci") }));
      const dark = s.page.getByRole("radio", { name: s.t("Dark", "Scuro"), exact: true });
      await dark.scrollIntoViewIfNeeded();
      await s.click(dark);
      await s.pause(1800);
      await s.click(s.page.getByRole("radio", { name: s.t("Light", "Chiaro"), exact: true }));
    },
  );
  await s.step(
    {
      en: "Her profile sets the language of the interface for her account. She only looks: nothing is saved.",
      it: "Il suo profilo imposta la lingua dell'interfaccia per il suo account. Lei guarda soltanto: non si salva nulla.",
    },
    async () => {
      await s.page.goto("/profilo");
      await s.settle();
      const lang = s.page.getByRole("heading", { name: s.t("Language", "Lingua"), exact: true }).first();
      await mid(lang);
      await s.spot(lang.locator("xpath=ancestor::section[1]"));
    },
  );
  await s.step(
    {
      en: "Just below, the appearance: theme and font, for her account on every device.",
      it: "Subito sotto, l'aspetto: tema e font, per il suo account su ogni dispositivo.",
    },
    async () => {
      const look = s.page.getByRole("heading", { name: s.t("Appearance", "Aspetto"), exact: true }).first();
      await mid(look);
      await s.spot(look.locator("xpath=ancestor::section[1]"));
    },
  );
  await s.step({
    en: "Menu, modules, saved views, roles, phase names and the portal are this organisation's own: see Configuration.",
    it: "Menu, moduli, viste salvate, ruoli, nomi delle fasi e portale sono quelli di questa organizzazione: si cambiano in Configurazione.",
  });
});
