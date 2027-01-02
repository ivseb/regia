// Aiuti della prova del modello «SDLC regolato» (sdlc-regulated.spec.ts). Preparano i dati ripetitivi via API,
// così la prova a schermo si concentra sui punti da vedere. Tutto in un'organizzazione nuova, mai nel demo.
import { createRequire } from "node:module";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { apiAs, call, createTenant, uniq } from "./fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");

/** Violazioni gravi (serious, critical) delle regole WCAG 2.1 A e AA nella pagina (serve `test.use({ bypassCSP: true })`). */
export async function axeSevere(page: Page): Promise<unknown[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; help: string; nodes: { target: string[] }[] }) => ({
        id: v.id,
        help: v.help,
        targets: v.nodes.slice(0, 5).map((n) => n.target),
      }));
  });
}

export type Playwright = Parameters<typeof apiAs>[0];
export type El = { id: string; key: string };

/** Un'organizzazione nuova con nome e identificativo unici (mai «avvio»). Accede come amministratore. */
export async function newOrganization(req: APIRequestContext): Promise<{ slug: string; name: string }> {
  const id = Date.now().toString(36) + Math.floor(Math.random() * 1e4).toString(36);
  const slug = `regolato-${id}`;
  const name = `Servizi regolati ${id}`;
  await createTenant(req, name, slug);
  return { slug, name };
}

/** Aggiunge alla nuova organizzazione una persona che ha già un account di sviluppo, con i ruoli indicati. */
export async function addPerson(
  admin: APIRequestContext,
  email: string,
  nome: string,
  ruoli: string[],
  tipo: "standard" | "requester" = "standard",
): Promise<string> {
  const roles = (await call<{ items: { id: string; key: string }[] }>(admin, "GET", "/api/v1/admin/roles")).items;
  const ids = ruoli.map((k) => {
    const r = roles.find((x) => x.key === k);
    expect(r, `ruolo ${k}`).toBeTruthy();
    return r!.id;
  });
  const m = await call<{ member_id: string }>(admin, "POST", "/api/v1/admin/members", {
    email,
    display_name: nome,
    member_type: tipo,
    mode: "create",
    role_ids: ids,
  });
  return m.member_id;
}

/** Id dell'applicazione con questo codice. */
export async function applicazione(req: APIRequestContext, codice: string): Promise<string> {
  const l = await call<{ items: { id: string; code: string }[] }>(req, "GET", "/api/v1/architecture/applications");
  const a = l.items.find((x) => x.code === codice);
  expect(a, `applicazione ${codice}`).toBeTruthy();
  return a!.id;
}

/** Imposta i campi di un elemento (per nome dell'opzione). */
export async function writeFields(req: APIRequestContext, key: string, fields: Record<string, unknown>) {
  const el = await call<{ element: { id: string; version: number } }>(req, "GET", `/api/v1/elements/${key}`);
  await call(req, "PATCH", `/api/v1/elements/${el.element.id}`, { version: el.element.version, fields });
}

/** Cambia lo stato di un elemento (via API). */
export async function passes(req: APIRequestContext, key: string, to: string, comment?: string) {
  const el = await call<{ element: { id: string } }>(req, "GET", `/api/v1/elements/${key}`);
  return call(req, "POST", `/api/v1/elements/${el.element.id}/transitions`, comment ? { to, comment } : { to });
}

type Revisione = { key: string; type_key: string; state: string };

/** Le valutazioni dell'elemento, per tipo. */
export async function valutazioni(req: APIRequestContext, key: string): Promise<Revisione[]> {
  return (await call<{ items: Revisione[] }>(req, "GET", `/api/v1/elements/${key}/reviews`)).items;
}

/** Compila e invia una valutazione che si chiude da sola con l'esito calcolato dalle risposte. */
export async function submitAssessment(req: APIRequestContext, key: string, risposte: Record<string, unknown>) {
  await call(req, "PUT", `/api/v1/reviews/${key}/answers`, { answers: risposte });
  await passes(req, key, "Inviata al team");
}

/** Un documento del piano, scritto da una persona e approvato con una firma sola da un'altra. */
export async function writeAndApprove(author: APIRequestContext, approver: APIRequestContext, page: string) {
  const now = await call<{ page: { id: string; version: number } }>(author, "GET", `/api/v1/kb/pages/${page}`);
  await call(author, "PUT", `/api/v1/kb/pages/${page}`, { base_version: now.page.version, ...FIRST_DRAFT });
  await call(author, "POST", `/api/v1/elements/${now.page.id}/transitions`, { to: "In revisione" });
  await approveDocument(approver, page);
}

/** Come writeAndApprove, per chi scrive dal portale: il business non legge lo spazio dei documenti. */
export async function writeFromPortalAndApprove(author: APIRequestContext, approver: APIRequestContext, page: string) {
  const at = `/api/v1/portal/documents/${page}`;
  const now = await call<{ doc: { version: number } }>(author, "GET", at);
  await call(author, "PUT", at, { base_version: now.doc.version, ...FIRST_DRAFT });
  await call(author, "POST", `${at}/review`, { comment: "" });
  await approveDocument(approver, page);
}

const FIRST_DRAFT = { body: "## Contenuto\nIl portale per i clienti.", note: "Prima stesura" };

async function approveDocument(approver: APIRequestContext, page: string) {
  type Step = { step_id: string; element_key: string };
  const inbox = (await call<{ items: Step[] }>(approver, "GET", "/api/v1/approvals/inbox")).items;
  const steps = inbox.filter((x) => x.element_key === page);
  expect(steps, `una firma sola su ${page}`).toHaveLength(1);
  await call(approver, "POST", `/api/v1/approvals/steps/${steps[0].step_id}/decision`, { decision: "approved" });
}

/** Il questionario di dimensione: sei domande sì/no, tutte «sì» dà «Grande», tutte «no» dà «Piccola». */
export function dimensionAnswers(grande: boolean): Record<string, boolean> {
  return {
    duration: grande,
    people: grande,
    applications: grande,
    budget: grande,
    users: grande,
    dependencies: grande,
  };
}

/** Un token di pipeline con i permessi per inviare dati e chiedere il gate. */
export async function tokenPipeline(
  admin: APIRequestContext,
  playwright: Playwright,
  baseURL: string,
): Promise<APIRequestContext> {
  const { token } = await call<{ token: string }>(admin, "POST", "/api/v1/me/tokens", {
    name: uniq("Pipeline"),
    scopes: ["devsecops.write", "devsecops.gate"],
  });
  return playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
}

const FORMATO = "regia.devsecops/v1";

export type Servizio = { name: string; repository: string; application: string };
export type Vulnerability = { id: string; severity: string; package: string; version: string; fixed_in?: string };

/** Dichiara il rilascio di una versione in un ambiente, con il numero del change se c'è. */
export async function declareRelease(
  ci: APIRequestContext,
  servizio: Servizio,
  versione: string,
  ambiente: string,
  opzioni: { change?: string; oreFa?: number } = {},
) {
  const at = new Date(Date.now() - (opzioni.oreFa ?? 1) * 3_600_000).toISOString();
  await call(ci, "POST", "/api/v1/devsecops/releases", {
    format: FORMATO,
    service: servizio,
    version: versione,
    environment: ambiente,
    at,
    ...(opzioni.change ? { change_number: opzioni.change } : {}),
  });
}

/** Invia il rapporto di scansione di una versione, con le vulnerabilità indicate. */
export async function sendScan(
  ci: APIRequestContext,
  servizio: Servizio,
  versione: string,
  vulnerabilita: Vulnerability[],
  oreFa = 1,
) {
  const at = new Date(Date.now() - oreFa * 3_600_000).toISOString();
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: FORMATO,
    service: servizio,
    version: versione,
    scanner: "grype",
    scanned_at: at,
    vulnerabilities: vulnerabilita.map((v) => ({ layer: "app", ...v })),
  });
}

export type GateOutcome = {
  status: number;
  result: string;
  reasons: { kind: string; label: string; status: string; message: string }[];
};

/** Chiede il gate di rilascio come la pipeline: 200 se passa, 409 se blocca (l'esito sta nel corpo). */
export async function askGate(
  ci: APIRequestContext,
  richiesta: { application: string; environment: string; version: string; change?: string },
): Promise<GateOutcome> {
  const r = await ci.post("/api/v1/devsecops/gate", { data: { format: FORMATO, ...richiesta } });
  const body = await r.json();
  expect([200, 409], `gate: ${r.status()} ${JSON.stringify(body).slice(0, 300)}`).toContain(r.status());
  return { status: r.status(), result: body.result, reasons: body.reasons ?? [] };
}

/** Il motivo di una regola del gate, per tipo (e, se serve, per etichetta). */
export function motivo(g: GateOutcome, kind: string, etichetta?: RegExp) {
  const m = g.reasons.find((r) => r.kind === kind && (!etichetta || etichetta.test(r.label)));
  expect(m, `motivo ${kind} del gate: ${JSON.stringify(g.reasons.map((r) => r.kind))}`).toBeTruthy();
  return m!;
}

/** Dal 22 dicembre al 2 gennaio il gate d'esempio blocca ogni rilascio. Per non far dipendere la prova dal giorno in cui gira, in quei giorni si toglie il blocco dall'ambiente. */
export async function withoutYearEndLock(admin: APIRequestContext) {
  const now = new Date();
  const m = now.getMonth() + 1;
  const g = now.getDate();
  if (!((m === 12 && g >= 22) || (m === 1 && g <= 2))) return;
  const cfg = await call<{
    policies: {
      environment: string;
      mode: string;
      override_enabled: boolean;
      override_hours: number;
      rules: { kind: string; params: Record<string, unknown> }[];
    }[];
  }>(admin, "GET", "/api/v1/devsecops/gate/config");
  const prod = cfg.policies.find((p) => p.environment === "production")!;
  for (const r of prod.rules) if (r.kind === "window") r.params = { ...r.params, blackouts: [] };
  await call(admin, "PUT", "/api/v1/devsecops/gate/policies/production", {
    mode: prod.mode,
    override_enabled: prod.override_enabled,
    override_hours: prod.override_hours,
    rules: prod.rules,
  });
}

/** Un ciclo di accettazione eseguito e firmato dal referente di business (via API, come lo farebbe dal portale). */
export async function uatSigned(
  admin: APIRequestContext,
  referente: APIRequestContext,
  opzioni: { applicazione: string; versione: string; progetto: string; spazio: string },
): Promise<string> {
  const obiettivo = await call(admin, "POST", "/api/v1/work/spaces/" + opzioni.spazio + "/items", {
    type: "story",
    title: uniq("Obiettivo del collaudo"),
  });
  const caso = await call(admin, "POST", "/api/v1/testing/cases", {
    verifies: [obiettivo.key],
    space: opzioni.spazio,
    title: uniq("Prova di accettazione"),
    steps: [{ action: "Si usa la funzione", expected: "Il risultato è quello atteso" }],
  });
  const nome = uniq(`UAT ${opzioni.versione}`);
  const ciclo = await call(admin, "POST", "/api/v1/testing/cycles", {
    name: nome,
    application: opzioni.applicazione,
    version: opzioni.versione,
    kind: "acceptance",
    project: opzioni.progetto,
  });
  await call(admin, "POST", `/api/v1/testing/cycles/${ciclo.id}/items`, { cases: [caso.key] });
  const vista = await call(admin, "GET", `/api/v1/testing/cycles/${ciclo.id}`);
  const esecuzione = await call(admin, "POST", `/api/v1/testing/items/${vista.items[0].id}/runs`);
  await call(admin, "PUT", `/api/v1/testing/runs/${esecuzione.id}/steps/1`, { status: "passed" });
  await call(admin, "POST", `/api/v1/testing/runs/${esecuzione.id}/finish`, {});
  await call(admin, "POST", `/api/v1/testing/cycles/${ciclo.id}/acceptance`);
  const inbox = await call<{ items: { step_id: string; title: string; approval_subject: string }[] }>(
    referente,
    "GET",
    "/api/v1/approvals/inbox",
  );
  const passo =
    inbox.items.find((i) => i.title.includes(nome)) ?? inbox.items.find((i) => i.approval_subject.includes("accept"));
  expect(passo, `passo di firma del ciclo ${nome}: ${JSON.stringify(inbox.items)}`).toBeTruthy();
  await call(referente, "POST", `/api/v1/approvals/steps/${passo!.step_id}/decision`, {
    decision: "approved",
    comment: "Provato dal mio reparto.",
  });
  expect((await call(admin, "GET", `/api/v1/testing/cycles/${ciclo.id}`)).acceptance.status).toBe("signed");
  return nome;
}

/** La prossima serata di martedì o giovedì (dalle 18:00 alle 21:00 UTC, cioè dalle 19 alle 22 o dalle 20 alle 23 a Roma: sempre dentro le 18-23 del modello). */
export function nextModelEvening(): { start: string; end: string } {
  const d = new Date();
  for (let i = 1; i < 9; i++) {
    const g = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate() + i, 18, 0, 0));
    if (g.getUTCDay() === 2 || g.getUTCDay() === 4)
      return { start: g.toISOString(), end: new Date(g.getTime() + 3 * 3_600_000).toISOString() };
  }
  throw new Error("nessuna serata trovata");
}

/** Decide, come chi ha chiamato, i passi di approvazione aperti di un elemento che può decidere (uno dopo l'altro). */
export async function approva(req: APIRequestContext, key: string): Promise<number> {
  let n = 0;
  for (let giro = 0; giro < 6; giro++) {
    const d = await call<{
      approvals: { status: string; steps: { id: string; decision: string; can_decide: boolean }[] }[];
    }>(req, "GET", `/api/v1/elements/${key}`);
    const passo = d.approvals
      .find((r) => r.status === "pending")
      ?.steps.find((s) => s.decision === "pending" && s.can_decide);
    if (!passo) break;
    await call(req, "POST", `/api/v1/approvals/steps/${passo.id}/decision`, {
      decision: "approved",
      comment: "Decisione della prova.",
    });
    n++;
  }
  return n;
}
