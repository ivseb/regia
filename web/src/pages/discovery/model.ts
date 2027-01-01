import type it from "../../i18n/it/discovery";
import { useT } from "../../i18n/react";
import { discoveryApi, type Access, type Change, type Result, type Source, type View } from "../../api/discoveryApi";
import type { Proposal } from "../../api/discoveryNotebookApi";

export type { Access, Change, Connection, Head, Index, Person, Result, Source, View } from "../../api/discoveryApi";
export type { Entry, Proposal, Task } from "../../api/discoveryNotebookApi";

type Key = keyof typeof it;
type Suffix<T> = T extends `discovery.${infer K}` ? K : never;
export type Label = Suffix<Key>;
export function useD() {
  const t = useT();
  return (k: Label) => t(("discovery." + k) as Key);
}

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
export const key = (s: Source) => s.id + ":" + s.version;
export const day = (at: string) => new Date(at).toLocaleDateString();
export const send = <T>(d: Desk, ch: Change, assist = false, signal?: AbortSignal) =>
  assist
    ? discoveryApi.assist<T>(d.view.space.id, d.tenant, ch, signal)
    : discoveryApi.change<T>(d.view.space.id, d.tenant, d.view.space.rev, ch, signal);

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
