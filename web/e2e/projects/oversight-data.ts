// Un'organizzazione con progetti fermi, a rischio, da seguire e in regola: nel database di prova nessun ritardo può nascere in
// un minuto, quindi la pagina si prova con risposte già pronte. I calcoli veri li provano internal/itest e il modulo.
import type { Page } from "@playwright/test";
import type { FollowedPath, OverseenProject, Overview, Times } from "../../src/api/oversightApi";

const livia = { id: "m1", name: "Livia Cornacchini" };
const nicolo = { id: "m2", name: "Nicolò Baricelli" };
const sales = { id: "u1", name: "Direzione Clienti" };
const claims = { id: "u2", name: "Operatività sinistri" };
const none = { due: 0, on_time: 0, late: 0, skipped: 0, missed: 0 };

const project = (n: number, title: string, p: Partial<OverseenProject>): OverseenProject => ({
  id: `p${n}`,
  key: `PRJ-${n}`,
  title,
  coordinators: [livia],
  departments: [sales],
  phase: "In esecuzione",
  days: 12,
  max_days: 120,
  state: "ok",
  reasons: [],
  next: null,
  counts: none,
  ...p,
});

export const overview: Overview = {
  projects: [
    project(1, "Firma digitale nell’app clienti", {
      phase: "In pianificazione",
      days: 31,
      max_days: 20,
      state: "stalled",
      change: "worse",
      reasons: [
        { code: "wait_review", what: "Sicurezza del progetto", who: "Sicurezza informatica", days: 14, limit: 5 },
        { code: "phase_over", what: "In pianificazione", days: 11 },
      ],
      counts: { due: 8, on_time: 4, late: 0, skipped: 2, missed: 2 },
    }),
    project(2, "Portale per gli agenti", {
      coordinators: [nicolo],
      days: 40,
      state: "at_risk",
      change: "new",
      reasons: [{ code: "started_open", what: "Privacy del progetto" }, { code: "signal_plan_over_budget" }],
      counts: { due: 9, on_time: 6, late: 1, skipped: 1, missed: 1 },
    }),
    project(3, "Preventivo auto in tre passi", {
      departments: [claims],
      phase: "In chiusura",
      days: 8,
      max_days: 20,
      state: "watch",
      reasons: [
        { code: "documents_missing", count: 1 },
        { code: "report_late", days: 1 },
      ],
      counts: { due: 7, on_time: 6, late: 0, skipped: 0, missed: 1 },
    }),
    project(4, "Archivio unico dei documenti", {
      coordinators: [nicolo],
      departments: [claims],
      days: 61,
      change: "recovered",
      next: { kind: "milestone", what: "Collaudo", date: "2027-01-18" },
      counts: { due: 5, on_time: 4, late: 1, skipped: 0, missed: 0 },
    }),
    project(5, "Moduli di denuncia online", {
      phase: "Disegno",
      days: 1,
      max_days: 5,
      next: { kind: "phase", what: "In pianificazione" },
    }),
  ],
  waits: [
    {
      kind: "review",
      id: "w1",
      project_id: "p1",
      what: "Sicurezza del progetto",
      who: "Sicurezza informatica",
      people: ["Beatrice Ondei"],
      days: 14,
      limit: 5,
      late: 9,
      holds: "In attesa del business",
      reminded: false,
    },
    {
      kind: "compile",
      id: "w2",
      project_id: "p1",
      what: "Checklist infrastrutturale",
      coordinator: true,
      people: ["Livia Cornacchini"],
      days: 6,
      limit: 5,
      late: 1,
      holds: "In attesa del business",
      reminded: true,
    },
    {
      kind: "approval",
      id: "w3",
      project_id: "p2",
      what: "Aumento del budget",
      who: "Finanza e controllo",
      days: 7,
      limit: 10,
      late: 0,
      reminded: false,
    },
  ],
  skips: [
    {
      kind: "passage",
      id: "s1",
      project_id: "p2",
      what: "In esecuzione",
      detail: ["Le valutazioni sono chiuse"],
      date: "2026-12-22T10:00:00Z",
      who: "Ruggero Taviani",
      reason: "La scadenza di legge è il 31 gennaio",
      read_at: null,
    },
    {
      kind: "by_admin",
      id: "s2",
      project_id: "p1",
      what: "field.locked.budget",
      detail: ["Firma digitale nell’app clienti"],
      date: "2026-12-02T10:00:00Z",
      who: "Ivan",
      reason: "Errore di battitura",
      read_at: "2026-12-18T10:00:00Z",
    },
  ],
  missing: [
    { project_id: "p3", kind: "document", what: "Verbale di collaudo", status: "missed" },
    { project_id: "p3", kind: "report", what: "biweekly", status: "missed", coordinator: true, late: 1 },
  ],
  since: "2026-12-18T10:00:00Z",
  can_act: true,
  can_mark: true,
};

const path: FollowedPath = {
  id: "p1",
  key: "PRJ-1",
  title: "Firma digitale nell’app clienti",
  counts: overview.projects[0].counts,
  groups: [
    {
      kind: "phase",
      name: "In pianificazione",
      current: true,
      steps: [
        { kind: "phase", what: "In pianificazione", status: "missed", days: 31, limit: 20, late: 11 },
        {
          kind: "review",
          what: "Sicurezza del progetto",
          status: "missed",
          who: "Sicurezza informatica",
          people: ["Beatrice Ondei"],
          days: 14,
          limit: 5,
          late: 9,
        },
        {
          kind: "review",
          what: "Privacy del progetto",
          status: "open",
          who: "Conformità e privacy",
          days: 3,
          limit: 5,
        },
        {
          kind: "gate",
          what: "Il budget è approvato",
          status: "skipped",
          who: "Ruggero Taviani",
          date: "2026-12-02",
          reason: "Il contratto scade a fine anno",
        },
      ],
    },
    {
      kind: "phase",
      name: "Disegno",
      current: false,
      steps: [
        { kind: "gate", what: "Chi coordina è nominato", status: "on_time" },
        { kind: "review", what: "Dimensione del progetto", status: "late", late: 2 },
      ],
    },
  ],
};

const times: Times = {
  months: 3,
  teams: [
    { team: "Sicurezza informatica", type: "project_security", median: 9, limit: 5, answers: 14, in_time: 5 },
    { team: "Esercizio", type: "infrastructure_checklist", median: 5, limit: 5, answers: 11, in_time: 7 },
    { team: "", coordinator: true, type: "project_size", median: 4, limit: 5, answers: 46, in_time: 37 },
  ],
  phases: [
    { phase: "Disegno", median: 4, max_days: 5, over: [] },
    { phase: "In pianificazione", median: 24, max_days: 20, over: ["Firma digitale nell’app clienti"] },
    { phase: "In esecuzione", median: null, max_days: 120, over: [] },
  ],
};

/** Mette le risposte pronte al posto del server; `sent` raccoglie che cosa la pagina ha chiesto di fare. */
export async function readyAnswers(page: Page, sent: { url: string; body: unknown }[] = []) {
  await page.route("**/api/v1/projects/oversight**", (r) => {
    const url = new URL(r.request().url()).pathname;
    if (r.request().method() === "POST") {
      sent.push({ url, body: r.request().postDataJSON() });
      return r.fulfill({ status: 204 });
    }
    return r.fulfill({ json: url.endsWith("/times") ? times : overview });
  });
  await page.route("**/api/v1/projects/*/followed-path", (r) => r.fulfill({ json: path }));
}
