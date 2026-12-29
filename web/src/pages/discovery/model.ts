import type it from "../../i18n/it/discovery";
import { useT } from "../../i18n/react";
import { call } from "../../api";
import type { AssistantState, Lookup, Picture, Reading, Reply } from "../../api/discoveryAssistantApi";
import type { DocumentState } from "../../api/discoveryDocumentApi";
import type { Decision, Lead, Material, Need, SourceKind, Topic } from "../../api/discoveryNotebookApi";

type Key = keyof typeof it;
type Suffix<T> = T extends `discovery.${infer K}` ? K : never;
export type Label = Suffix<Key>;
export function useD() {
  const t = useT();
  return (k: Label) => t(("discovery." + k) as Key);
}
export type Access = "owner" | "read" | "edit" | "publish" | "admin";
export type Person = {
  id: string;
  holder_id: string;
  kind: "member" | "group" | "unit";
  name: string;
  access: Access;
  reason: string;
  until: string | null;
};
export type Head = {
  id: string;
  rev: number;
  title: string;
  goal: string;
  access: Access;
  changed: string;
  archived: boolean;
  unread: boolean;
  /** Chi ha scritto nome e problema; `text` è un nome provvisorio preso dalle prime parole. */
  title_by: "person" | "ai" | "text";
  goal_by: "person" | "ai";
  /** Si aspetta la proposta di Regia. */
  naming: boolean;
  /** Chi guarda non partecipa: la vede perché amministra. `owner` è il nome del titolare. */
  outside: boolean;
  owner: string;
};
export type Index = {
  items: Head[];
  create: boolean;
};
export type Source = {
  id: string;
  kind: SourceKind;
  title: string;
  version: number;
  private: boolean;
  name: string;
  body?: string;
  excerpt?: string;
  at: string;
  mine: boolean;
};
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
type Approval = "pending" | "deferred" | "approved" | "approved_with_conditions" | "rejected" | "cancelled";
export type Connection = {
  id: string;
  version: number;
  demand: string;
  confidential?: boolean;
  state: string;
  project?: string;
  decision?: Approval;
  can_project: boolean;
  transferred: boolean;
  changed: boolean;
  locked: boolean;
  decisions?: { version: number; decision: Approval; matches: boolean; open: boolean }[];
};
export type View = {
  space: Head;
  people: Person[];
  sources: Source[];
  records: Entry[];
  topics: Topic[];
  leads: Lead[];
  materials: Material[];
  decisions: Decision[];
  needs: Need[];
  links: Connection[];
  ai: boolean;
  ai_reason: "organisation" | "budget" | "billing" | "drafts" | "model" | "service";
  configure: boolean;
  repositories?: string[];
  projects: boolean;
  demand: boolean;
  knowledge: boolean;
  architecture: boolean;
  repository: boolean;
  /** Se si può guardare il codice che è in produzione, oltre a quello di adesso. */
  production: boolean;
  readings: Reading[];
  assistant: AssistantState;
  lookups: Lookup[];
  picture: Picture;
  document: DocumentState;
  /** Le risposte di chi guarda a cui l'AI sta lavorando o che aspettano una conferma, una per voce. */
  replies: Reply[];
};
export type Change = { action: string; [k: string]: unknown };
export type Result = { id: string; requests?: string[]; duplicate?: boolean; project?: string };
/** Che cosa si sta aggiungendo; un incontro può nascere da una pista, già con persona e argomento. */
export type Adding = { kind: "menu" | "meeting" | "file" | "text"; people?: string; topic?: string };
export type Desk = {
  member: string;
  /** Quando sono stati letti i dati, in millisecondi. */
  now: number;
  view: View;
  tenant: string;
  busy: boolean;
  edit: boolean;
  manage: boolean;
  publish: boolean;
  go: (page: Page, item?: string) => void;
  add: (seed: Adding) => void;
  /** Il pannello per aggiungere materiale è aperto. */
  adding: boolean;
  /** Apre la chat con questa domanda; assente se l'AI non si può usare. */
  ask?: (question: string) => void;
  /** Apre la chat per ragionare su queste voci; assente se l'AI non si può usare. */
  talk?: (items: string[]) => void;
  /** Dice alla chat quali voci la persona ha davanti. */
  looking?: (items: string[]) => void;
  save: (ch: Change, after?: (r: Result) => void) => void;
};
export const url = "/discovery";
export const key = (s: Source) => s.id + ":" + s.version;
export const day = (at: string) => new Date(at).toLocaleDateString();
export const send = <T>(d: Desk, ch: Change, assist = false, signal?: AbortSignal) =>
  call<T>(
    "POST",
    url + "/" + d.view.space.id + (assist ? "/assist" : ""),
    { ...ch, tenant: d.tenant, ...(!assist && { rev: d.view.space.rev }) },
    undefined,
    signal,
  );
export const proposalText = (c: Proposal) =>
  [
    c.body.trim(),
    ...(c.fields ?? []).map((f) => f.name + "\n" + f.text),
    ...(c.questions ?? []).map((q) => [q.question, q.who].filter(Boolean).join(" · ")),
    c.requirements?.join("\n"),
    c.criteria,
    c.impacts,
    c.estimate,
    ...(c.tasks ?? []).map((t) =>
      [t.title, t.app, t.start && t.start + " – " + t.end, t.days ? t.days + " gg" : ""].filter(Boolean).join(" · "),
    ),
  ]
    .filter(Boolean)
    .join("\n\n");
export const isPublish = (r: Access) => r === "publish" || r === "owner" || r === "admin";
export type Page = "home" | "sources" | "document" | "requests" | "people";
const pages: Page[] = ["home", "sources", "document", "requests", "people"];
/** I nomi delle pagine di prima del documento: restano nei segnalibri e nelle risposte dell'assistente. */
const formerPages = ["vision", "questions", "analysis", "candidates"];
export const pageOf = (name?: string): Page | undefined =>
  pages.find((p) => p === name) ?? (name && formerPages.includes(name) ? "document" : undefined);
export type Session = { tenant: string; member: string };
