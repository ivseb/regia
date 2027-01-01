import { call, q, queryString } from "../http";
import type { Application } from "./architectureTypes";
import type { AssistantState, Lookup, Picture, Reading, Reply } from "./discoveryAssistantApi";
import type { DocumentState } from "./discoveryDocumentApi";
import type { Decision, Entry, Lead, Material, Need, SourceKind, Topic } from "./discoveryNotebookApi";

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

const base = "/discovery";
const space = (id: string) => base + "/" + q(id);

export const discoveryApi = {
  list: (filter: string, offset: number, signal?: AbortSignal) =>
    call<Index>("GET", base + queryString({ q: filter, offset }), undefined, undefined, signal),
  create: (tenant: string, text: string, kind: "" | "files") =>
    call<Result>("POST", base, { action: "create", tenant, text, kind }),
  view: (id: string, signal?: AbortSignal) => call<View>("GET", space(id), undefined, undefined, signal),
  /** La revisione è quella letta prima della modifica. */
  change: <T = Result>(id: string, tenant: string, rev: number | undefined, change: Change, signal?: AbortSignal) =>
    call<T>("POST", space(id), { ...change, tenant, rev }, undefined, signal),
  /** Le richieste all’assistente hanno un endpoint separato e non inviano la revisione del quaderno. */
  assist: <T>(id: string, tenant: string, change: Change, signal?: AbortSignal) =>
    call<T>("POST", space(id) + "/assist", { ...change, tenant }, undefined, signal),
  applications: (search: string, signal?: AbortSignal) =>
    call<{ items: Application[] }>(
      "GET",
      "/architecture/applications" + queryString({ limit: 8, q: search }),
      undefined,
      undefined,
      signal,
    ),
};
