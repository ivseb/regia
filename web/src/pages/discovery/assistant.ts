import { useSyncExternalStore } from "react";
import { useQuery } from "@tanstack/react-query";
import { discoveryAssistantApi, type Lookup, type Reading, type Verdict } from "../../api/discoveryAssistantApi";
import type itCatalog from "../../i18n/it/discovery-assistant";
import { lookup } from "../../i18n/core";
import { useT } from "../../i18n/react";
import type { Params } from "../../i18n/types";
import { readDraft, writeDraft } from "../../lib/formDraft";
import type { Change, Desk, Source } from "./model";

type Suffix<T> = T extends `discovery.assistant.${infer K}` ? K : never;
export type AssistantLabel = Suffix<keyof typeof itCatalog>;
/** I testi di ciò che l'AI legge, propone e risponde. */
export function useA() {
  const t = useT();
  return (k: AssistantLabel, p?: Params) => t(("discovery.assistant." + k) as keyof typeof itCatalog, p);
}

const reasons = ["quota", "repository", "choose", "production", "access", "timeout", "private", "interrupted"] as const;
/** Perché l'AI non ha finito, in parole che dicono che cosa fare. */
export function useFailure() {
  const t = useA();
  return (code = "") => {
    const known = reasons.find((r) => r === code);
    return known ? t(`failure.${known}`) : (lookup("errors." + code) ?? t("failure.other"));
  };
}

const consents = new Set<string>();
const watching = new Set<() => void>();
const watchConsent = (changed: () => void) => {
  watching.add(changed);
  return () => watching.delete(changed);
};

/** Il consenso a mandare testi al servizio AI si dà una volta per Discovery e vale finché la scheda del browser resta aperta, per tutti i comandi della pagina. */
export function useAiConsent(d: Desk) {
  const key = ["discovery", d.member, d.view.space.id, "ai"].join(":");
  const given = useSyncExternalStore(watchConsent, () => consents.has(key) || !!readDraft<boolean>(key));
  return {
    given,
    give: () => {
      writeDraft(key, true);
      consents.add(key);
      for (const changed of watching) changed();
    },
  };
}

export const readingOf = (d: Desk, source: string): Reading | undefined =>
  d.view.readings.find((r) => r.source_id === source);
export const isWorking = (x: { state: string }) => x.state === "asked" || x.state === "running";
/** I testi comuni che nessuno ha ancora fatto leggere, o la cui lettura non è riuscita. */
export const toRead = (d: Desk) =>
  d.view.sources.filter((s) => {
    const reading = readingOf(d, s.id);
    if (s.private || s.kind === "code" || !s.excerpt?.trim()) return false;
    return !reading || reading.state === "failed" || (reading.version < s.version && !isWorking(reading));
  });
/** In attesa che il servizio AI torni a rispondere: riparte da sola. */
export const isPaused = (x: { state: string; error?: string }) => x.state === "asked" && !!x.error;
/** Il materiale che la lettura automatica prenderà da sola tra poco. */
export const willRead = (d: Desk, source: Source) =>
  d.view.assistant.can_read &&
  d.view.assistant.reading &&
  !source.private &&
  source.kind !== "code" &&
  (source.excerpt ?? "").trim().length >= 60;
export const lookupOf = (d: Desk, source: string): Lookup | undefined =>
  d.view.lookups.find((l) => l.source_id === source);
/** Chi può modificare può anche cercare nel codice, se c'è almeno un repository che può leggere. */
export const canLookInCode = (d: Desk) => d.edit && d.view.ai && !!d.view.repositories?.length;

/** Ciò che l'AI ha trovato in una fonte. Si rilegge quando cambia la lettura o una decisione. */
export function useSuggestions(d: Desk, source: Source, enabled: boolean) {
  const reading = readingOf(d, source.id);
  return useQuery({
    queryKey: [
      "discovery",
      d.tenant,
      d.member,
      d.view.space.id,
      "suggestions",
      source.id,
      [reading?.version, reading?.state, reading?.pending, reading?.total].join(),
    ],
    enabled,
    queryFn: ({ signal }) => discoveryAssistantApi.suggestions(d.view.space.id, source.id, signal),
    placeholderData: (old) => old,
    gcTime: 0,
    retry: false,
  });
}
export const verdictChange = (verdict: Verdict): Change => ({ action: "verdict", verdict });
