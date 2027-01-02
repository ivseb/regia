// Legge tutto ciò che serve al pannello di un elemento.
import { useMemo } from "react";
import { useQueries, useQuery } from "@tanstack/react-query";
import { api, processEditorApi } from "../../api";
import { blocksApi } from "../../api/blocksApi";
import { elementPanelApi } from "../../api/elementPanelApi";
import { fieldsApi } from "../../api/fieldsApi";
import { normalize } from "../processEditor/model";
import { reviewsApi } from "../../api/reviewsApi";
import { mainPath, published, withDraft, type PanelState } from "./model";
import { reviewState, SCOPES } from "./reviews";

export const linksQuery = { queryKey: ["element-links"], queryFn: elementPanelApi.links };

export function useElement(typeKey: string, processKey: string | undefined) {
  const key = processKey ?? "";
  const enabled = key !== "";
  const process = useQuery({ queryKey: ["process", key], queryFn: () => api.process(key), enabled });
  const meta = useQuery({ queryKey: ["processMeta", key], queryFn: () => processEditorApi.meta(key), enabled });
  const fields = useQuery({ queryKey: ["type-fields", typeKey], queryFn: () => fieldsApi.typeFields(typeKey) });
  const locks = useQuery({ queryKey: ["blocchi", typeKey], queryFn: () => blocksApi.type(typeKey) });
  const links = useQuery(linksQuery);
  // I tipi di valutazione servono solo dove il percorso ne può aprire.
  const reviews = useQuery({
    queryKey: ["review-config"],
    queryFn: reviewsApi.config,
    enabled: typeKey in SCOPES,
    retry: false,
  });
  const all = [process, meta, fields, locks, links];
  const [p, m, f, l, k] = [process.data, meta.data, fields.data, locks.data, links.data];
  const r = reviews.data;
  const waiting = reviews.isLoading;
  const data = useMemo(() => {
    if (!p || !m || !f || !l || !k || waiting) return undefined;
    const types = (r?.types ?? []).filter((x) => !x.archived && SCOPES[typeKey]?.includes(x.scope)).map(reviewState);
    // Fuori dallo stato che si modifica: pubblicare un questionario non deve far perdere le modifiche in corso.
    const questionnaires = Object.fromEntries(
      (r?.types ?? []).map((x) => [x.key, { key: x.template_key, name: x.template ?? "" }]),
    );
    const base = published(p.current, f.items, l.items, k.items, types);
    const start = p.draft ? withDraft(base, p.draft, p.draft_changes) : base;
    return { process: p, meta: m, locks: l, base, start, questionnaires };
  }, [p, m, f, l, k, r, waiting, typeKey]);
  return { data, error: all.find((q) => q.error)?.error };
}

export type ElementData = NonNullable<ReturnType<typeof useElement>["data"]>;

/**
 * Dove si ricorda la bozza di chi non ha ancora messo in vigore. Il nome cambia con lo stato di
 * partenza: una bozza scritta su regole che nel frattempo qualcun altro ha cambiato non si riprende.
 */
export function draftKey(processKey: string, start: PanelState): string {
  let h = 0;
  for (const c of JSON.stringify(start)) h = (Math.imul(h, 31) + c.charCodeAt(0)) | 0;
  return `elemento.${processKey}.${h}`;
}

/** Le fasi in vigore degli altri elementi, per scegliere in quale scatta un legame. */
export function usePhases(processes: Record<string, string>): (typeKey: string) => string[] {
  const keys = Object.entries(processes);
  const found = useQueries({
    queries: keys.map(([, key]) => ({ queryKey: ["process", key], queryFn: () => api.process(key) })),
  });
  return (typeKey) => {
    const i = keys.findIndex(([k]) => k === typeKey);
    return i < 0 ? [] : mainPath(normalize(found[i].data?.current)).map((p) => p.name);
  };
}
