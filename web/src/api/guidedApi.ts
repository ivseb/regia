import { call, q, queryString } from "../http";
import type { Member } from "./requestTypes";

export const standardFields = ["idea", "people", "goal", "boundary", "scope", "example", "constraint"] as const;
export const detailedFields = [...standardFields, "exception", "acceptance", "handover"] as const;
export type Field = (typeof detailedFields)[number] | "title" | "summary" | "weight";
export type Point = Field | "ready";
export type Note = { title: string; summary: string; question: string; why: string; check: string };
export type TalkFile = { name: string; text: string };
export type Turn = {
  n: number;
  author: string;
  author_id: string;
  at: string;
  said: string;
  unknown: boolean;
  file?: string;
  reply: string;
  question: string;
  about: string;
  choices: string[];
  ask_who?: string;
  ask_text?: string;
};
export type Draft = {
  id: string;
  owner: string;
  revision: number;
  stage: "demand" | "idea";
  request?: string;
  published?: string;
  portal?: string;
  entry?: string;
  answers: Partial<Record<Field, string>>;
  people: { id: string; name: string }[];
  recent: {
    revision: number;
    author: string;
    at: string;
    field: Field | "invite" | "revoke" | "publish" | "portal" | "talk";
    text: string;
  }[];
  turns: Turn[];
  advice: {
    scenario?: "channels" | "transfer" | "continuity";
    focus: "tax" | "commission" | "payment" | "claims" | "digital" | "data" | "general";
    clash: boolean;
    multi?: boolean;
    next: Point;
    size?: "small" | "medium" | "large";
    matches?: { app: string; code: string; key: string; capability: string; recorded: boolean; via?: string }[];
  };
};
export type Edit = {
  field: Field | "invite" | "revoke" | "publish" | "delete";
  text?: string;
  title?: string;
  entry?: string;
};

export type GuideIndex = {
  enabled: boolean;
  items: {
    id: string;
    title: string;
    stage: Draft["stage"];
    owner: string;
    at: string;
    published: boolean;
    source?: string;
  }[];
};

export type Say = { text?: string; unknown?: boolean; file?: TalkFile };
type TalkInput = Say & { tenant?: string; turn: number; consent: boolean; entry: string };
type Start = { request: string } | { text: string };

const base = "/demand/guides";
const draft = (id: string) => base + "/" + q(id);

export const guidedApi = {
  list: (signal?: AbortSignal) => call<GuideIndex>("GET", base, undefined, undefined, signal),
  configure: (tenant: string | undefined, enabled: boolean) =>
    call<{ tenant: string; enabled: boolean }>("PUT", "/tenant/guided-drafts", { tenant, enabled }),
  get: (id: string, signal?: AbortSignal) => call<Draft>("GET", draft(id), undefined, undefined, signal),
  start: (tenant: string | undefined, input: Start) => call<Draft>("POST", base, { tenant, ...input }),
  /** Una modifica restituisce la bozza aggiornata, una cancellazione risponde con 204. */
  save: (id: string, tenant: string | undefined, revision: number, edit: Edit) => {
    const body = { ...edit, tenant, revision };
    return edit.field === "delete" ? call<undefined>("DELETE", draft(id), body) : call<Draft>("PATCH", draft(id), body);
  },
  suggest: (id: string, tenant: string | undefined, revision: number, signal: AbortSignal) =>
    call<Note>("POST", draft(id) + "/suggest", { tenant, revision, consent: true }, undefined, signal),
  members: (search: string, signal?: AbortSignal) =>
    call<{ items: Member[] }>("GET", "/members" + queryString({ q: search }), undefined, undefined, signal),
  readFile: (file: File) => {
    const form = new FormData();
    form.append("file", file);
    return call<TalkFile>("POST", base + "/file", form);
  },
  talk: (id: string, body: TalkInput, signal: AbortSignal) =>
    call<Draft>("POST", draft(id) + "/talk", body, undefined, signal),
};
