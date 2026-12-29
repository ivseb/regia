import { useState } from "react";
import { useIsMutating, useQuery, useQueryClient } from "@tanstack/react-query";
import type itCatalog from "../../i18n/it/discovery-notebook";
import { useT } from "../../i18n/react";
import type { Params } from "../../i18n/types";
import { ApiError } from "../../http";
import { useExitWarning, useSingleSubmission } from "../../components/ui";
import { firma, readDraft, writeDraft } from "../../lib/formDraft";
import {
  discoveryNotebookApi,
  type Decision,
  type Lead,
  type Material,
  type Need,
  type Topic,
} from "../../api/discoveryNotebookApi";
import { send, type Change, type Desk, type Result, type Source } from "./model";

type Suffix<T> = T extends `discovery.notebook.${infer K}` ? K : never;
export type NotebookLabel = Suffix<keyof typeof itCatalog>;
export function useN() {
  const t = useT();
  return (k: NotebookLabel, p?: Params) => t(("discovery.notebook." + k) as keyof typeof itCatalog, p);
}

export const rootKey = (d: Desk) => ["discovery", d.tenant, d.member, d.view.space.id];

/**
 * Salva una voce del quaderno. La pagina è già aggiornata quando il salvataggio risulta concluso.
 * `busy` vale per ogni salvataggio in corso sulla stessa Discovery: un secondo comando partito prima
 * della rilettura avrebbe la revisione vecchia e verrebbe rifiutato come se l'avesse cambiata un altro.
 * `done` parte prima della rilettura, e anche se la voce è già sparita dalla pagina: chi elimina la
 * voce che sta guardando deve lasciarla da qui, perché il seguito di `mutate` si perde con la sua scheda.
 */
export function useSaveEntry(d: Desk, done?: () => void) {
  const cache = useQueryClient();
  const mutationKey = [...rootKey(d), "save"];
  const save = useSingleSubmission({
    mutationKey,
    mutationFn: (ch: Change) => send<Result>(d, ch),
    onSuccess: done,
    onSettled: () => cache.invalidateQueries({ queryKey: rootKey(d) }),
  });
  return { ...save, busy: useIsMutating({ mutationKey }) > 0 };
}
export function useUpload(d: Desk) {
  const cache = useQueryClient();
  return useSingleSubmission({
    mutationFn: ({ file, ...f }: { file: File } & Parameters<typeof discoveryNotebookApi.upload>[3]) =>
      discoveryNotebookApi.upload(d.view.space.id, d.tenant, file, f),
    onSettled: () => cache.invalidateQueries({ queryKey: rootKey(d) }),
  });
}
export const topicChange = (topic: Partial<Topic>): Change => ({ action: "topic", notebook: { topic } });
export const leadChange = (lead: Partial<Lead>): Change => ({ action: "lead", notebook: { lead } });
export const materialChange = (material: Partial<Material>): Change => ({ action: "material", notebook: { material } });
export const decisionChange = (decision: Partial<Decision>): Change => ({ action: "decision", notebook: { decision } });
export const needChange = (need: Partial<Need>): Change => ({ action: "need", notebook: { need } });
export const isConflict = (e: unknown) => e instanceof ApiError && e.status === 409;

/** Le versioni di una fonte con il testo: si rileggono quando nell'elenco compare una versione nuova. */
export function useSourceText(d: Desk, source: Source) {
  return useQuery({
    queryKey: [...rootKey(d), "text", source.id, source.version, source.private],
    queryFn: ({ signal }) => discoveryNotebookApi.versions(d.view.space.id, source.id, signal),
    placeholderData: (old) => old,
    gcTime: 0,
    retry: false,
  });
}

/** Le versioni precedenti di un testo del documento o di una bozza, lette quando si aprono. */
export function useVersions(d: Desk, id: string, open: boolean) {
  return useQuery({
    queryKey: [...rootKey(d), "versions", id, d.view.space.rev],
    enabled: open,
    queryFn: ({ signal }) => discoveryNotebookApi.versions(d.view.space.id, id, signal),
    placeholderData: (old) => old,
    gcTime: 0,
    retry: false,
  });
}

export const materialOf = (d: Desk, source: string): Material =>
  d.view.materials.find((m) => m.source_id === source) ?? {
    source_id: source,
    topic_id: "",
    meeting_id: "",
    held_at: null,
    people: "",
    area: "",
    questions: [],
    file_name: "",
    file_size: 0,
    rev: 0,
  };
export const canWrite = (d: Desk, s: Source) =>
  d.edit &&
  (s.mine || d.view.space.access === "admin" || (!s.private && (s.kind === "interview" || s.kind === "minutes")));
export const ownsSource = (d: Desk, s: Source) => d.edit && (s.mine || d.view.space.access === "admin");

type Kept<T> = { value: T; base: number; origin: T };
/**
 * La bozza di una voce che anche altri possono cambiare. Finché non si tocca segue i dati salvati;
 * da quando si scrive resta quella della persona, anche se nel frattempo arriva una versione nuova:
 * `stale` lo dice, e `keep` o `discard` scelgono quale delle due tenere. Resta nella sessione del
 * browser se si cambia pagina.
 */
export function useEntryDraft<T>(key: string, saved: T, rev: number) {
  const [kept, set] = useState<Kept<T> | null>(() => readDraft<Kept<T>>(key));
  const same = !kept || firma(kept.value) === firma(kept.origin) || firma(kept.value) === firma(saved);
  const store = (next: Kept<T> | null) => {
    set(next);
    writeDraft(key, next);
  };
  const free = useExitWarning(!same, () => writeDraft(key, null));
  return {
    value: same ? saved : kept.value,
    base: same ? rev : kept.base,
    dirty: !same,
    stale: !same && kept.base !== rev,
    change: (value: T) => store(same ? { value, base: rev, origin: saved } : { ...kept, value }),
    keep: () => kept && store({ ...kept, base: rev }),
    discard: () => {
      free();
      store(null);
    },
  };
}
