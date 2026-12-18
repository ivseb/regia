import { request, type APIRequestContext, type Locator } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import { PASSWORD } from "../../e2e/fixtures";

const F: Film = {
  id: "03-portafoglio-budget",
  chapter: 3,
  title: { en: "Portfolio and budget", it: "Portafoglio e budget" },
  intro: {
    en: "The instant payments request joins the ranking, but the budget does not cover it. See who decides and how.",
    it: "I bonifici istantanei entrano in graduatoria, ma il budget non basta. Vedi chi decide e come.",
  },
  points: {
    en: [
      "Read the ranking and the cut line",
      "See what the budget covers",
      "Try and save two scenarios",
      "Raise the area's allocation",
    ],
    it: [
      "Leggere la graduatoria e la linea di taglio",
      "Vedere cosa copre il budget",
      "Provare e salvare due scenari",
      "Alzare lo stanziamento dell'area",
    ],
  },
  next: { en: "Next: projects.", it: "Poi: progetti." },
};

const BASE = process.env.E2E_URL || `http://e2e.localhost:${process.env.E2E_PORT || 8149}`;
const AREA = "Banca digitale";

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

  // ---- Preparazione fuori ripresa: un'area propria, tre richieste valutate e uno stanziamento che non basta.
  const admin = await api("admin");
  const pmoApi = await api("pmo");
  const rq = await api("richiedente");
  const units = (await call(admin, "GET", "/api/v1/org/units")).items as { id: string; name: string }[];
  const unit =
    units.find((u) => u.name === AREA) ??
    (await call(admin, "POST", "/api/v1/org/units", { name: AREA, kind: "business_unit" }));
  if (!unit?.id) throw new Error("Area demo non disponibile");

  const marta = ((await call(admin, "GET", "/api/v1/members")).items as { id: string; display_name: string }[]).find(
    (m) => m.display_name === "Marta Ferri",
  )!.id;
  // Lo stanziamento di un'area lo vede chi lo gestisce: Davide ne è il responsabile.
  const davide = ((await call(admin, "GET", "/api/v1/members")).items as { id: string; display_name: string }[]).find(
    (m) => m.display_name === "Davide Costa",
  )!.id;
  await call(admin, "PUT", `/api/v1/org/units/${unit.id}/members/${davide}`, { role: "manager" });
  const periods = (await call(admin, "GET", "/api/v1/budget/periods")).items as {
    id: string;
    name: string;
    root_id: string;
  }[];
  const per = periods.find((p) => p.name === "2027")!;

  // Via le richieste di prove precedenti: l'area riparte pulita.
  const old = (await call(pmoApi, "GET", `/api/v1/portfolio/control-room?unit=${unit.id}&period=${per.id}`)).ranking
    .items as { id: string }[];
  for (const o of old)
    await call(admin, "POST", `/api/v1/elements/${o.id}/transitions`, {
      to: "Ritirata",
      comment: "Preparazione della guida.",
    }).catch(() => {});
  for (const sc of (await call(pmoApi, "GET", "/api/v1/portfolio/control-room")).scenarios as {
    id: string;
    name: string;
  }[]) {
    await call(pmoApi, "DELETE", `/api/v1/portfolio/scenarios/${sc.id}`).catch(() => {});
  }

  const mk = async (title: string, high: number, vals: Record<string, number>) => {
    const r = await call(rq, "POST", "/api/v1/demand/requests", {
      title,
      description: "Richiesta della guida.",
      requesting_unit_id: unit.id,
      sponsor_id: marta,
      fields: { urgenza: "Alta" },
    });
    await call(admin, "PATCH", `/api/v1/demand/requests/${r.id}`, {
      estimate_low_cents: high - 500_000,
      estimate_high_cents: high,
      budget_period_id: per.id,
    });
    await call(rq, "POST", `/api/v1/elements/${r.id}/transitions`, { to: "Inviata" });
    const ev = await call(pmoApi, "GET", `/api/v1/demand/requests/${r.id}/evaluation`);
    const values: Record<string, { value: number }> = {};
    for (const [k, v] of Object.entries(vals)) values[k] = { value: v };
    await call(pmoApi, "POST", `/api/v1/demand/requests/${r.id}/evaluation`, {
      version_id: ev.scorecard.id,
      values,
      comment: "Valutazione per il comitato.",
    });
    return r as { id: string; key: string };
  };
  const title = s.t("Instant payments in the mobile app", "Bonifici istantanei nell'app mobile");
  await mk(s.t("Digital onboarding of new customers", "Apertura del conto a distanza"), 5_000_000, {
    valore_strategico: 5,
    beneficio_economico: 5,
    urgenza_normativa: 2,
    rischio_esecuzione: 3,
    allineamento_architetturale: 5,
  });
  await mk(s.t("Virtual cards for young customers", "Carte virtuali per i giovani"), 4_000_000, {
    valore_strategico: 5,
    beneficio_economico: 4,
    urgenza_normativa: 1,
    rischio_esecuzione: 3,
    allineamento_architetturale: 5,
  });
  await mk(title, 4_500_000, {
    valore_strategico: 5,
    beneficio_economico: 4,
    urgenza_normativa: 1,
    rischio_esecuzione: 3,
    allineamento_architetturale: 4,
  });

  // Lo stanziamento dell'area per il 2027: 100.000 €, quanto basta per le prime due.
  const tree = (await call(admin, "GET", `/api/v1/budget/tree?period_id=${per.id}`)).items as {
    id: string;
    org_unit_id: string | null;
  }[];
  const node = tree.find((n) => n.org_unit_id === unit.id);
  if (node)
    await call(admin, "PUT", `/api/v1/budget/allocations/${node.id}/amount`, {
      amount_cents: 10_000_000,
      reason: "Preparazione della guida.",
    });
  else
    await call(admin, "POST", "/api/v1/budget/allocations", {
      period_id: per.id,
      parent_id: per.root_id,
      org_unit_id: unit.id,
      amount_cents: 10_000_000,
    });
  await admin.dispose();
  await rq.dispose();
  await pmoApi.dispose();

  // ---- Davide Costa, PMO
  await s.login("pmo", "/control-room");
  await opening(s, F);
  const h1 = s.page.getByRole("heading", { level: 1, name: s.t("Portfolio", "Portafoglio"), exact: true });
  await h1.waitFor();
  await s.step(
    {
      en: "Davide Costa, from the PMO, opens the portfolio: every request in one ranking, by score.",
      it: "Davide Costa, della PMO, apre il portafoglio: tutte le richieste in un'unica graduatoria, per punteggio.",
    },
    async () => {
      await s.spot(s.page.getByRole("region", { name: s.t("Ranking and cut line", "Graduatoria e linea di taglio") }));
    },
  );

  await s.step(
    {
      en: "He looks only at the Digital banking area, where the instant payments request landed, for 2027.",
      it: "Guarda solo l'area Banca digitale, dove è finita la richiesta dei bonifici istantanei, per il 2027.",
    },
    async () => {
      await s.click(s.page.getByRole("combobox", { name: s.t("Area", "Area"), exact: true }));
      const cerca = s.page.getByRole("combobox", { name: /^(Cerca|Search)/ });
      if (await cerca.isVisible().catch(() => false)) await s.type(cerca, AREA);
      await s.click(s.page.getByRole("option", { name: new RegExp(AREA) }).first());
      const periodo = s.page.getByRole("combobox", { name: s.t("Period", "Periodo"), exact: true });
      await periodo.waitFor();
      await s.click(periodo);
      await s.click(s.page.getByRole("option", { name: /2027/ }).first());
      await s.page.locator("#cabina-origine").filter({ hasText: AREA }).waitFor();
    },
  );

  await s.step(
    {
      en: "The area has 100 k€ allocated for 2027. The budget panel shows where the line falls: two requests fit, the third does not.",
      it: "L'area ha 100 k€ stanziati per il 2027. Il pannello del budget dice dove cade la linea: due richieste entrano, la terza no.",
    },
    async () => {
      await s.spot(s.page.getByRole("region", { name: s.t("Available budget", "Budget disponibile") }));
    },
  );

  const row = s.page.getByRole("row").filter({ hasText: title }).first();
  await s.step(
    {
      en: "“Instant payments in the mobile app” is third, 45 k€: just below the line, outside the budget.",
      it: "«Bonifici istantanei nell'app mobile» è terza, 45 k€: appena sotto la linea, fuori dal budget.",
    },
    async () => {
      await mid(row);
      await s.spot(row);
      await s.photo();
    },
  );

  const slider = s.page.getByRole("slider", { name: s.t("Cut line", "Linea di taglio") });
  await s.step(
    {
      en: "Davide opens the simulation and moves the line down one place. The budget turns negative.",
      it: "Davide apre «Simula» e sposta la linea di un posto. Il budget va in negativo.",
    },
    async () => {
      await s.page.evaluate(() => window.scrollTo({ top: 0 }));
      await s.click(s.page.getByTestId("cabina-simula-apri"));
      await slider.focus();
      await s.press("ArrowDown");
      await s.page
        .getByRole("region", { name: s.t("Available budget", "Budget disponibile") })
        .scrollIntoViewIfNeeded();
      await s.spot(s.page.getByRole("region", { name: s.t("Available budget", "Budget disponibile") }));
    },
  );

  const nome = s.page.getByRole("textbox", { name: s.t("Scenario name", "Nome dello scenario") });
  const salva = s.page.getByRole("button", { name: s.t(/^Save the scenario/, /^Salva lo scenario/) });
  const nomeA = s.t("Within the budget", "Dentro il budget");
  const nomeB = s.t("With instant payments", "Con i bonifici istantanei");
  await s.step(
    {
      en: "He keeps this version as a scenario, “With instant payments”, to show the committee what it would cost.",
      it: "Tiene questa versione come scenario, «Con i bonifici istantanei», per mostrare al comitato quanto costerebbe.",
    },
    async () => {
      if (!(await nome.isVisible()))
        await s.click(s.page.getByRole("heading", { name: s.t("Scenarios", "Scenari"), exact: true }));
      await mid(nome);
      await s.type(nome, nomeB);
      await s.click(salva);
      await s.page.getByRole("listitem").filter({ hasText: nomeB }).waitFor();
    },
  );

  await s.step(
    {
      en: "Then back to the line the budget allows, saved as a second scenario, “Within the budget”.",
      it: "Poi torna alla linea che il budget consente e la salva come secondo scenario, «Dentro il budget».",
    },
    async () => {
      await slider.focus();
      await s.press("ArrowUp");
      await mid(nome);
      await s.type(nome, nomeA);
      await s.click(salva);
      await s.page.getByRole("listitem").filter({ hasText: nomeA }).waitFor();
    },
  );

  await s.step(
    {
      en: "The two scenarios side by side: what is inside, what is outside, what is left of the budget.",
      it: "I due scenari affiancati: cosa entra, cosa resta fuori, quanto budget avanza.",
    },
    async () => {
      const pick = async (label: string, value: string) => {
        const c = s.page.getByRole("combobox", { name: label, exact: true });
        await mid(c);
        await s.click(c);
        await s.click(s.page.getByRole("option", { name: value, exact: true }));
      };
      await pick(s.t("Scenario A", "Scenario A"), nomeA);
      await pick(s.t("Scenario B", "Scenario B"), nomeB);
      const cmp = s.page.locator("[data-cabina-compare]");
      await cmp.waitFor();
      await mid(cmp);
      await s.spot(cmp);
    },
  );

  // ---- Giulia Bassi, Finanza
  await s.login("finanza", `/budget?periodo=${per.id}`);
  await s.page
    .getByRole("heading", { level: 1, name: s.t("Budget by area", "Budget per area"), exact: true })
    .waitFor();
  const areaRow = s.page.locator(`[data-node="${AREA}"]`);
  await areaRow.waitFor();
  await s.step(
    {
      en: "The scenario goes to Giulia Bassi, in Finance. This is the 2027 budget tree: the Digital banking area has 100 k€.",
      it: "Lo scenario arriva a Giulia Bassi, della Finanza. È l'albero del budget 2027: l'area Banca digitale ha 100 k€.",
    },
    async () => {
      await mid(areaRow);
      await s.spot(areaRow);
    },
  );

  await s.step(
    {
      en: "The committee backs the payments. Giulia edits the allocation in place and raises it to 140 k€.",
      it: "Il comitato sostiene i pagamenti. Giulia modifica lo stanziato direttamente nella riga e lo porta a 140 k€.",
    },
    async () => {
      await s.click(areaRow.getByRole("button", { name: s.t(/Edit the allocation of/, /Modifica lo stanziato di/) }));
      const input = s.page.getByLabel(s.t(`New allocation of ${AREA}`, `Nuovo stanziato di ${AREA}`));
      await input.fill("");
      await s.type(input, "140000");
      const salvato = s.page.waitForResponse(
        (r) => r.request().method() !== "GET" && r.url().includes("/api/v1/budget/allocations/") && r.ok(),
      );
      await s.click(s.page.getByRole("button", { name: s.t("Save", "Salva"), exact: true }));
      await salvato;
      await input.waitFor({ state: "detached" });
      await s.spot(areaRow);
    },
  );

  // ---- Di nuovo il portafoglio
  await s.login("pmo", "/control-room");
  await s.page.getByRole("heading", { level: 1, name: s.t("Portfolio", "Portafoglio"), exact: true }).waitFor();
  await s.step(
    {
      en: "Back in the portfolio the same area now has 140 k€: all three requests fit without moving the line by hand.",
      it: "Di nuovo nel portafoglio la stessa area ha 140 k€: tutte e tre le richieste entrano senza spostare la linea a mano.",
    },
    async () => {
      await s.click(s.page.getByRole("combobox", { name: "Area", exact: true }));
      const cerca = s.page.getByRole("combobox", { name: /^(Cerca|Search)/ });
      if (await cerca.isVisible().catch(() => false)) await s.type(cerca, AREA);
      await s.click(s.page.getByRole("option", { name: new RegExp(AREA) }).first());
      const periodo = s.page.getByRole("combobox", { name: s.t("Period", "Periodo"), exact: true });
      await periodo.waitFor();
      await s.click(periodo);
      await s.click(s.page.getByRole("option", { name: /2027/ }).first());
      await s.page.locator("#cabina-origine").filter({ hasText: AREA }).waitFor();
      await s.spot(s.page.getByRole("region", { name: s.t("Available budget", "Budget disponibile") }));
    },
  );
  await s.step(
    {
      en: "The allocation now covers the request. The scenario alone cannot approve it or fund it.",
      it: "Lo stanziamento ora copre la richiesta. Lo scenario da solo non la approva né la finanzia.",
    },
    async () => {
      await mid(row);
      await s.spot(row);
    },
  );
  await s.step({
    en: "Criteria, weights, thresholds and approvers are the organisation's own: set in the settings, no code.",
    it: "Criteri, pesi, soglie e chi approva sono dell'organizzazione: si cambiano nelle impostazioni, senza codice.",
  });
});
