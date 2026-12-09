// Aiuti della prova del modello «SDLC regolato» (sdlc-regolato.spec.ts). Preparano i dati ripetitivi via API,
// così la prova a schermo si concentra sui punti da vedere. Tutto in un'organizzazione nuova, mai nel demo.
import { createRequire } from "node:module";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { apiAs, call, createTenant, uniq } from "./fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");

/** Violazioni gravi (serious, critical) delle regole WCAG 2.1 A e AA nella pagina (serve `test.use({ bypassCSP: true })`). */
export async function axeGravi(page: Page): Promise<unknown[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, { runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] }, resultTypes: ["violations"] });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; help: string; nodes: { target: string[] }[] }) => ({ id: v.id, help: v.help, targets: v.nodes.slice(0, 5).map((n) => n.target) }));
  });
}

export type Playwright = Parameters<typeof apiAs>[0];
export type El = { id: string; key: string };

/** Un'organizzazione nuova con nome e identificativo unici (mai «avvio»). Accede come amministratore. */
export async function nuovaOrganizzazione(req: APIRequestContext): Promise<{ slug: string; name: string }> {
  const id = Date.now().toString(36) + Math.floor(Math.random() * 1e4).toString(36);
  const slug = `regolato-${id}`;
  const name = `Servizi regolati ${id}`;
  await createTenant(req, name, slug);
  return { slug, name };
}

/** Aggiunge alla nuova organizzazione una persona che ha già un account di sviluppo, con i ruoli indicati. */
export async function aggiungiPersona(admin: APIRequestContext, email: string, nome: string, ruoli: string[], tipo: "standard" | "requester" = "standard"): Promise<string> {
  const roles = (await call<{ items: { id: string; key: string }[] }>(admin, "GET", "/api/v1/admin/roles")).items;
  const ids = ruoli.map((k) => {
    const r = roles.find((x) => x.key === k);
    expect(r, `ruolo ${k}`).toBeTruthy();
    return r!.id;
  });
  const m = await call<{ member_id: string }>(admin, "POST", "/api/v1/admin/members", { email, display_name: nome, member_type: tipo, mode: "create", role_ids: ids });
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
export async function scriviCampi(req: APIRequestContext, key: string, fields: Record<string, unknown>) {
  const el = await call<{ element: { id: string; version: number } }>(req, "GET", `/api/v1/elements/${key}`);
  await call(req, "PATCH", `/api/v1/elements/${el.element.id}`, { version: el.element.version, fields });
}

/** Cambia lo stato di un elemento (via API). */
export async function passa(req: APIRequestContext, key: string, to: string, comment?: string) {
  const el = await call<{ element: { id: string } }>(req, "GET", `/api/v1/elements/${key}`);
  return call(req, "POST", `/api/v1/elements/${el.element.id}/transitions`, comment ? { to, comment } : { to });
}

type Revisione = { key: string; type_key: string; state: string };

/** Le valutazioni dell'elemento, per tipo. */
export async function valutazioni(req: APIRequestContext, key: string): Promise<Revisione[]> {
  return (await call<{ items: Revisione[] }>(req, "GET", `/api/v1/elements/${key}/reviews`)).items;
}

/** Compila, invia, prende in carico e conclude una valutazione (chi chiama è del team valutatore o amministratore). */
export async function concludiValutazione(req: APIRequestContext, key: string, risposte: Record<string, unknown>, esito: string, nota = "Esito della prova.") {
  await call(req, "PUT", `/api/v1/reviews/${key}/answers`, { answers: risposte });
  await passa(req, key, "Inviata al team");
  await passa(req, key, "In esame");
  await call(req, "POST", `/api/v1/reviews/${key}/decision`, { outcome: esito, note: nota });
}

/** Il questionario di dimensione: sei domande sì/no, tutte «sì» dà «Grande», tutte «no» dà «Piccola». */
export function risposteDimensione(grande: boolean): Record<string, boolean> {
  return { durata: grande, persone: grande, applicazioni: grande, budget: grande, utenti: grande, dipendenze: grande };
}

/** Un token di pipeline con i permessi per inviare dati e chiedere il gate. */
export async function tokenPipeline(admin: APIRequestContext, playwright: Playwright, baseURL: string): Promise<APIRequestContext> {
  const { token } = await call<{ token: string }>(admin, "POST", "/api/v1/me/tokens", { name: uniq("Pipeline"), scopes: ["devsecops.write", "devsecops.gate"] });
  return playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
}

const FORMATO = "regia.devsecops/v1";

/** Dichiara una versione in produzione e il suo rapporto di scansione, con le vulnerabilità indicate. */
export async function versioneInProduzione(
  ci: APIRequestContext, servizio: { name: string; repository: string; application: string }, versione: string,
  vulnerabilita: { id: string; severity: string; package: string; version: string; fixed_in?: string }[], oreFa = 48,
) {
  const at = new Date(Date.now() - oreFa * 3_600_000).toISOString();
  await call(ci, "POST", "/api/v1/devsecops/releases", { format: FORMATO, service: servizio, version: versione, environment: "prod", at });
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: FORMATO, service: servizio, version: versione, scanner: "grype", scanned_at: at,
    vulnerabilities: vulnerabilita.map((v) => ({ layer: "app", ...v })),
  });
}

/** Decide, come chi ha chiamato, i passi di approvazione aperti di un elemento che può decidere (uno dopo l'altro). */
export async function approva(req: APIRequestContext, key: string): Promise<number> {
  let n = 0;
  for (let giro = 0; giro < 6; giro++) {
    const d = await call<{ approvals: { status: string; steps: { id: string; decision: string; can_decide: boolean }[] }[] }>(req, "GET", `/api/v1/elements/${key}`);
    const passo = d.approvals.find((r) => r.status === "pending")?.steps.find((s) => s.decision === "pending" && s.can_decide);
    if (!passo) break;
    await call(req, "POST", `/api/v1/approvals/steps/${passo.id}/decision`, { decision: "approved", comment: "Decisione della prova." });
    n++;
  }
  return n;
}
