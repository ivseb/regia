import { call, q, queryString } from "../http";

export type Task = { title: string; app?: string; start?: string; end?: string; days?: number };
export type Proposal = {
  title: string;
  body: string;
  answer?: string;
  confirmed?: boolean;
  evidence?: string[];
  requirements?: string[];
  criteria?: string;
  impacts?: string;
  estimate?: string;
  tasks?: Task[];
  /** Le cose che servono da cui la bozza è nata. */
  needs?: string[];
  /** Il testo viene dal documento; `base` è quello che la richiesta aveva già, `apps` le applicazioni da proporre. */
  document?: boolean;
  base?: string;
  apps?: { id: string; name: string; reason: string }[];
  /** I campi della richiesta che il documento compila; `base` è quello che il campo aveva già. */
  fields?: { key: string; name: string; base?: string; text: string }[];
  /** Le cose da decidere: sulla richiesta restano aperte finché qualcuno risponde. */
  questions?: { question: string; who?: string }[];
};
/** Una versione di una bozza di richiesta. */
export type Entry = { id: string; kind: "candidate"; version: number; content: Proposal; name: string; at: string };

export type TopicState = "open" | "undecided" | "clear";
export type Topic = {
  id: string;
  title: string;
  known: string;
  state: TopicState;
  /** Fonti comuni da cui viene il testo, come «id:versione». */
  cites: string[];
  position: number;
  rev: number;
  name: string;
  at: string;
};
export const leadKinds = ["person", "office", "supplier", "former", "document", "idea"] as const;
export type LeadKind = (typeof leadKinds)[number];
export type LeadState = "todo" | "waiting" | "done" | "dead" | "unconfirmed";
export type Lead = {
  id: string;
  topic_id: string;
  parent_id: string;
  kind: LeadKind;
  title: string;
  note: string;
  suggested_by: string;
  state: LeadState;
  waiting_since: string | null;
  rev: number;
  name: string;
  at: string;
};
export type Question = { text: string; done: boolean };
export type Material = {
  source_id: string;
  topic_id: string;
  meeting_id: string;
  held_at: string | null;
  people: string;
  /** Da che parte dell'azienda viene: il documento cita l'area, non le persone. */
  area: string;
  questions: Question[];
  file_name: string;
  file_size: number;
  rev: number;
};
export type Option = { text: string; who: string; cites: string[] };
export type Decision = {
  id: string;
  topic_id: string;
  question: string;
  options: Option[];
  chosen: number | null;
  decided_by: string;
  decided_at: string | null;
  rev: number;
  name: string;
  at: string;
};
export type Need = { id: string; topic_id: string; text: string; note: string; rev: number; name: string; at: string };
export type TopicVersion = { version: number; title: string; known: string; name: string; at: string };
export type SourceHit = { id: string; passage: string };
/** `code` è una risposta trovata nel codice del prodotto: nasce da una domanda, non si carica. */
export type SourceKind = "interview" | "minutes" | "note" | "document" | "code";
export type SourceText = {
  id: string;
  version: number;
  title: string;
  kind: SourceKind;
  private: boolean;
  name: string;
  at: string;
  mine: boolean;
  body?: string;
};

export const discoveryNotebookApi = {
  /** Le versioni di una voce, dalla più recente. Di una fonte arriva il testo intero. */
  versions: (id: string, source: string, signal?: AbortSignal) =>
    call<{ sources: SourceText[]; topics: TopicVersion[]; records: Entry[] }>(
      "GET",
      "/discovery/" + q(id) + "/history/" + q(source),
      undefined,
      undefined,
      signal,
    ),
  search: (id: string, text: string, signal?: AbortSignal) =>
    call<{ hits: SourceHit[] }>(
      "GET",
      "/discovery/" + q(id) + "/search" + queryString({ q: text }),
      undefined,
      undefined,
      signal,
    ),
  upload: (id: string, tenant: string, file: File, f: { kind: SourceKind; private: boolean; meeting?: string }) => {
    const form = new FormData();
    form.append("tenant", tenant);
    form.append("kind", f.kind);
    form.append("private", String(f.private));
    form.append("consent", String(!f.private));
    if (f.meeting) form.append("meeting", f.meeting);
    // Il file va per ultimo: il server legge prima i campi.
    form.append("file", file);
    return call<{ id: string; duplicate?: boolean }>("POST", "/discovery/" + q(id) + "/files", form);
  },
  fileUrl: (id: string, source: string) => "/api/v1/discovery/" + q(id) + "/files/" + q(source),
};
