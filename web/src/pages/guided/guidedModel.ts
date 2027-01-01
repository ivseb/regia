import { ApiError } from "../../http";
import { standardFields, detailedFields, type Draft, type Field, type Point } from "../../api/guidedApi";
import type { EntryView } from "../../api/portalCatalogApi";
import type { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

/** I campi che escono dal racconto, nell'ordine in cui si leggono. */
const told = ["people", "goal", "weight", "boundary", "scope", "example", "constraint"] as const;
export type T = ReturnType<typeof useT>;

export const fieldsOf = (d: Draft): readonly Field[] =>
  d.stage === "demand" ? detailedFields : d.turns.length ? ["idea", ...told] : standardFields;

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
