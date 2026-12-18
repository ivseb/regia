// Dati della storia comune delle guide pratiche: Demo S.p.A. (una banca) vuole i «Bonifici istantanei
// nell'app mobile». Si preparano via API, fuori ripresa, e si possono rilanciare: i progetti dei giri
// precedenti con lo stesso titolo vengono annullati, il team dell'app mobile si riusa.
import { request, type APIRequestContext } from "@playwright/test";
import { advance, apiAs, call, memberId, newRequest } from "../e2e/fixtures";
import type { Studio } from "./studio";

export const BASE = process.env.E2E_URL || `http://e2e.localhost:${process.env.E2E_PORT || 8149}`;
export const pw = { request };

type Item = { id: string; key: string; title: string };

export const titoli = (s: Studio) => ({
  richiesta: s.t("Instant payments in the mobile app", "Bonifici istantanei nell'app mobile"),
  wpMobile: s.t("Mobile app: instant transfer", "App mobile: bonifico istantaneo"),
  wpPagamenti: s.t("Payments engine: instant transfers", "Motore dei pagamenti: bonifici istantanei"),
  epicMobile: s.t("Instant payments", "Bonifici istantanei"),
  collaudo: s.t("Acceptance testing", "Collaudo"),
  rilascio: s.t("Mobile app 3.2.0 release", "Rilascio App mobile 3.2.0"),
});

/**
 * Il team dell'app mobile è «Mobile», quello che i dati demo danno all'applicazione «App mobile clienti» (e a cui
 * nasce l'epic del work package): vi entrano Paolo Riva, Anna Moretti e Marco Ricci, che prima non aveva nessuno.
 */
export async function teamAppMobile(admin: APIRequestContext) {
  const cerca = async () =>
    (
      await call<{ items: { id: string; name: string; space_key: string | null }[] }>(
        admin,
        "GET",
        "/api/v1/work/teams",
      )
    ).items.find((t) => t.name === "Mobile")!;
  const t = await cerca();
  for (const [n, pct] of [
    ["Anna Moretti", 100],
    ["Marco Ricci", 100],
    ["Paolo Riva", 50],
  ] as const) {
    await call(admin, "PUT", `/api/v1/work/teams/${t.id}/members`, {
      member_id: await memberId(admin, n),
      allocation_pct: pct,
    });
  }
  return (await cerca())!;
}

/** Annulla (non si possono cancellare) le story, gli epic e gli sprint che i giri precedenti hanno lasciato sulla board del team, perché la ripresa la mostri pulita. */
export async function pulisciSpazio(admin: APIRequestContext, spazio: string | null) {
  if (!spazio) return;
  const annulla = (id: string) =>
    admin.fetch(`/api/v1/elements/${id}/transitions`, {
      method: "POST",
      data: { to: "Annullato", comment: "Giro precedente della ripresa." },
    });
  for (let giro = 0; giro < 3; giro++) {
    const b = await call<any>(admin, "GET", `/api/v1/work/spaces/${spazio}/backlog`);
    for (const sp of b.sprints ?? []) {
      await admin.fetch(`/api/v1/work/sprints/${sp.key}/close`, { method: "POST", data: { move_to: "backlog" } });
      await admin.fetch(`/api/v1/work/sprints/${sp.key}/cancel`, {
        method: "POST",
        data: { comment: "Giro precedente della ripresa." },
      });
    }
    for (const it of b.items ?? []) await annulla(it.id);
    for (const [id] of Object.entries(b.epics ?? {})) await annulla(id);
    const bo = await call<any>(admin, "GET", `/api/v1/work/spaces/${spazio}/board?sprint=tutti`);
    for (const c of bo.cards ?? []) await annulla(c.id);
  }
}

export async function chiudiStory(req: APIRequestContext, key: string, membro: string) {
  await call(req, "PUT", `/api/v1/work/elements/${key}/assignee`, { member_id: membro });
  const el = await call<any>(req, "GET", `/api/v1/elements/${key}`);
  await call(req, "POST", `/api/v1/elements/${el.element.id}/transitions`, { to: "In corso" });
  await call(req, "POST", `/api/v1/elements/${el.element.id}/transitions`, { to: "Fatto" });
}

/**
 * Come `budgetApprovato` dei test, ma su un esercizio proprio delle guide: l'esercizio aperto della demo ha un
 * plafond che i giri ripetuti (di tutti) esauriscono. Si cerca l'esercizio «Guide pratiche» e, se manca, si crea.
 */
async function budgetGuide(admin: APIRequestContext, key: string) {
  type Ov = {
    fiscal_years: { id: string; name: string; status: string }[];
    categories: { id: string; code: string }[];
  };
  const ov = await call<Ov>(admin, "GET", "/api/v1/finance/overview");
  let fy = ov.fiscal_years.find((f) => f.name === "Guide pratiche")?.id;
  if (!fy)
    fy = (
      await call<{ id: string }>(admin, "POST", "/api/v1/finance/fiscal-years", {
        name: "Guide pratiche",
        start_date: "9500-01-01",
        end_date: "9500-12-31",
      })
    ).id;
  const cat = (ov.categories.find((c) => c.code === "CONS") ?? ov.categories[0]).id;
  const b = await call<{ id: string }>(admin, "POST", "/api/v1/finance/budgets", {
    element: key,
    fiscal_year_id: fy,
    note: "Budget delle guide",
    lines: [{ cost_category_id: cat, amount_cents: 4_500_000 }],
  });
  const sent = await call<{ status: string }>(admin, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
  if (sent.status !== "approved") {
    const sp = (await apiAs(pw, BASE, "sponsor")).req;
    const d = await call<{
      approvals: { status: string; subject?: string; steps: { id: string; can_decide: boolean }[] }[];
    }>(sp, "GET", `/api/v1/elements/${key}`);
    const step = d.approvals
      .find((r) => r.status === "pending" && r.subject === "budget")!
      .steps.find((s) => s.can_decide)!;
    await call(sp, "POST", `/api/v1/approvals/steps/${step.id}/decision`, { decision: "approved" });
    await sp.dispose();
  }
}

/**
 * La richiesta «Bonifici istantanei nell'app mobile» approvata dallo sponsor e il progetto che ne nasce, con
 * Davide Costa project manager. Restituisce un contesto API da amministratore e le chiavi.
 */
export async function progettoBonifici(s: Studio) {
  const T = titoli(s);
  const admin = (await apiAs(pw, BASE, "admin")).req;
  const squadre = await call<{ items: { name: string; space_key: string | null }[] }>(
    admin,
    "GET",
    "/api/v1/work/teams",
  );
  await pulisciSpazio(admin, squadre.items.find((t) => t.name === "Mobile")?.space_key ?? null);
  const elenco = await call<{ items: { key: string; id: string; title: string }[] }>(admin, "GET", "/api/v1/projects");
  for (const p of elenco.items.filter(
    (x) => x.title === "Instant payments in the mobile app" || x.title === "Bonifici istantanei nell'app mobile",
  )) {
    await admin.fetch(`/api/v1/elements/${p.id}/transitions`, {
      method: "POST",
      data: { to: "Annullato", comment: "Giro precedente della ripresa." },
    });
  }

  const rich = (await apiAs(pw, BASE, "richiedente")).req;
  const { id, key } = await newRequest(rich, T.richiesta, {
    extra: {
      description: s.t(
        "Let customers send instant bank transfers from the mobile app, with a daily limit and an immediate outcome notification.",
        "Permettere ai clienti di fare bonifici istantanei dall'app mobile, con un limite giornaliero e la notifica immediata dell'esito.",
      ),
    },
  });
  await rich.dispose();
  const dm = (await apiAs(pw, BASE, "dm")).req;
  await advance(dm, id, "Triage", "Valutazione");
  await call(dm, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 4_000_000,
    estimate_high_cents: 4_500_000,
  });
  await advance(dm, id, "Prioritizzazione");
  const app = async (code: string) =>
    (await call<any>(dm, "GET", `/api/v1/architecture/applications?q=${code}`)).items.find(
      (a: { code: string }) => a.code === code,
    ).id as string;
  await call(dm, "POST", `/api/v1/demand/requests/${id}/impacts`, {
    application_id: await app("APP-MOB"),
    change_kind: "change",
    estimate_effort_days: 40,
  });
  await call(dm, "POST", `/api/v1/demand/requests/${id}/impacts`, {
    application_id: await app("PAY"),
    change_kind: "change",
    estimate_effort_days: 30,
  });
  const el = await call<any>(dm, "GET", `/api/v1/elements/${id}`);
  await call(dm, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await budgetGuide(admin, key);
  await advance(dm, id, "Approvazione");
  await dm.dispose();
  const sp = (await apiAs(pw, BASE, "sponsor")).req;
  const inbox = await call<{ items: { step_id: string; element_key: string }[] }>(sp, "GET", "/api/v1/approvals/inbox");
  const step = inbox.items.find((i) => i.element_key === key)!;
  await call(sp, "POST", `/api/v1/approvals/steps/${step.step_id}/decision`, { decision: "approved", comment: "OK" });
  await sp.dispose();

  const { project } = await call<{ project: { key: string } }>(admin, "GET", `/api/v1/demand/requests/${key}/project`);
  const pk = project.key;
  await call(admin, "PUT", `/api/v1/elements/${pk}/stakeholders/project_manager`, {
    reason: "Guida",
    member_id: await memberId(admin, "Davide Costa"),
  });
  await call(admin, "PUT", `/api/v1/elements/${pk}/stakeholders/business_owner`, {
    reason: "Guida",
    member_id: await memberId(admin, "Luca Neri"),
  });

  const mobile = await teamAppMobile(admin);
  const pay = (await call<{ items: { id: string; name: string }[] }>(admin, "GET", "/api/v1/work/teams")).items.find(
    (t) => t.name === "Payments",
  )!;
  const plan = await call<{ items: (Item & { application: string })[] }>(admin, "GET", `/api/v1/projects/${pk}/plan`);
  const wpM = plan.items.find((i) => i.application === "App mobile clienti")!;
  const wpP = plan.items.find((i) => i.application === "Modulo pagamenti")!;
  await call(admin, "PATCH", `/api/v1/plan-items/${wpM.id}`, { title: T.wpMobile });
  await call(admin, "PUT", `/api/v1/elements/${wpM.key}/stakeholders/team_lead`, {
    reason: "Guida",
    member_id: await memberId(admin, "Paolo Riva"),
  });
  await call(admin, "PATCH", `/api/v1/plan-items/${wpP.id}`, { title: T.wpPagamenti, team_id: pay.id });
  await call(admin, "PUT", `/api/v1/plan-items/${wpM.id}/schedule`, {
    start: "2027-02-01",
    end: "2027-03-31",
    cascade: false,
  });
  await call(admin, "PUT", `/api/v1/plan-items/${wpP.id}/schedule`, {
    start: "2027-02-01",
    end: "2027-02-26",
    cascade: false,
  });
  await call(admin, "POST", `/api/v1/projects/${pk}/items`, {
    kind: "milestone",
    title: T.collaudo,
    date: "2027-03-15",
  });
  const me = await call<any>(admin, "GET", "/api/v1/me");
  return {
    admin,
    key: pk,
    requestKey: key,
    wpM,
    wpP,
    mobile,
    pay,
    memberAdmin: me.active_tenant.member_id as string,
    T,
  };
}

/**
 * Il work package dell'app mobile è già passato al team: coinvolto dal PM, accettato da Paolo Riva (da qui nasce
 * l'epic «Bonifici istantanei» sulla board del team) e con le story nel backlog, tutte senza sprint.
 */
export async function epicBonifici(s: Studio, d: Awaited<ReturnType<typeof progettoBonifici>>) {
  const T = d.T;
  await call(d.admin, "POST", `/api/v1/elements/${d.wpM.id}/transitions`, { to: "Proposto", comment: "Guida" });
  const lead = (await apiAs(pw, BASE, "lead")).req;
  await call(lead, "POST", `/api/v1/elements/${d.wpM.id}/transitions`, { to: "Accettato", comment: "Guida" });
  await lead.dispose();
  const wp = await call<{ epics: { key: string }[] }>(d.admin, "GET", `/api/v1/plan-items/${d.wpM.key}`);
  const epicKey = wp.epics[0].key;
  const ep = await call<any>(d.admin, "GET", `/api/v1/elements/${epicKey}`);
  await call(d.admin, "PATCH", `/api/v1/elements/${ep.element.id}`, {
    version: ep.element.version,
    title: T.epicMobile,
  });
  const spazio = epicKey.split("-")[0];
  const voci: [string, number][] =
    s.lang === "en"
      ? [
          ["Transfer confirmation screen", 5],
          ["Daily limit", 3],
          ["Outcome notification", 3],
          ["PDF receipt for the transfer", 2],
          ["Beneficiary name check", 5],
        ]
      : [
          ["Schermata di conferma del bonifico", 5],
          ["Limite giornaliero", 3],
          ["Notifica di esito", 3],
          ["Ricevuta in PDF del bonifico", 2],
          ["Verifica del nome del beneficiario", 5],
        ];
  const stories: string[] = [];
  for (const [titolo, punti] of voci)
    stories.push(
      (
        await call<{ key: string }>(d.admin, "POST", `/api/v1/work/spaces/${spazio}/items`, {
          type: "story",
          title: titolo,
          parent: epicKey,
          fields: { punti },
        })
      ).key,
    );
  return { epicKey, spazio, stories, titoli: voci.map((v) => v[0]) };
}
