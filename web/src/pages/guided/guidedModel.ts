// La bozza guidata com'è sul server, i suoi campi e il testo che ne esce.
import { ApiError, call } from "../../api";
import type { EntryView } from "../../api/portalCatalogApi";
import type { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

const standard = ["idea", "people", "goal", "boundary", "scope", "example", "constraint"] as const;
const detailed = [...standard, "exception", "acceptance", "handover"] as const;
/** I campi che escono dal racconto, nell'ordine in cui si leggono. */
const told = ["people", "goal", "weight", "boundary", "scope", "example", "constraint"] as const;
export type Field = (typeof detailed)[number] | "title" | "summary" | "weight";
export type Point = Field | "ready";
export type Note = { title: string; summary: string; question: string; why: string; check: string };
export type TalkFile = { name: string; text: string };
export type Turn = {
  n: number;
  author: string;
  author_id: string;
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
export type T = ReturnType<typeof useT>;

export const fieldsOf = (d: Draft): readonly Field[] =>
  d.stage === "demand" ? detailed : d.turns.length ? ["idea", ...told] : standard;

export function question(t: T, d: Draft, k: Point) {
  if (k === "scope" && d.advice.scenario === "channels") return t("ideaGuide.channelScope");
  if (k === "example" && d.advice.scenario === "transfer") return t("ideaGuide.correction");
  if (k === "acceptance" && d.advice.scenario === "continuity") return t("ideaGuide.continuity");
  if (k === "boundary" && d.advice.focus === "digital" && d.advice.clash) return t("ideaGuide.where");
  if (k === "boundary") return t(`ideaGuide.boundary.${d.advice.focus}`);
  return t(`ideaGuide.q.${k}`);
}

export function report(t: T, d: Draft) {
  const intro = d.answers.summary || d.answers.idea;
  return [
    d.request,
    intro,
    ...fieldsOf(d)
      .filter((k) => k !== "idea" && d.answers[k])
      .map((k) => t(`ideaGuide.label.${k}`) + "\n" + d.answers[k]),
  ]
    .filter(Boolean)
    .join("\n\n");
}

export function titleOf(d: Draft) {
  return (
    d.answers.title ||
    d.answers.idea
      ?.split(/[\n.!?]/)[0]
      ?.trim()
      .slice(0, 120) ||
    ""
  );
}

/** Le voci del modulo dell'organizzazione che il racconto ha già riempito, con il loro nome. */
export function formRows(d: Draft, entry?: EntryView) {
  const answers = d.answers as Record<string, string | undefined>;
  return (entry?.fields ?? []).flatMap((f) => {
    const value = answers["form." + f.key];
    return value ? [{ key: f.key, label: f.name, value }] : [];
  });
}

/** Il messaggio di un errore dell'AI che la persona può capire; gli altri restano a ErrorNote. */
export const talkErrorKey = (error: unknown): Key | undefined =>
  error instanceof ApiError
    ? error.status === 409 && error.code !== "ai.interview_limit"
      ? "ideaGuide.talk.moved"
      : undefined
    : error
      ? "ideaGuide.talk.cut"
      : undefined;

export const guidedApi = {
  readFile: (file: File) => {
    const form = new FormData();
    form.append("file", file);
    return call<TalkFile>("POST", "/demand/guides/file", form);
  },
  talk: (id: string, body: Record<string, unknown>, signal: AbortSignal) =>
    call<Draft>("POST", "/demand/guides/" + id + "/talk", body, undefined, signal),
};
