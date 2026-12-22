// I nomi della criticità delle applicazioni scelti dall'azienda (Configurazione → Applicazioni,
// internal/api/criticality.go). I valori di sistema (low, medium, high, critical) restano quelli che usano gli SLA e
// le regole delle vulnerabilità: qui cambia solo come si chiamano a schermo. Senza un nome dell'azienda vale
// quello di sistema. I nomi stanno in un deposito di modulo, così CRITICALITY (ui.tsx) e CRIT_NAME (vulnApi.ts)
// li leggono senza cambiare forma; useCriticalityLabels li carica e fa ridisegnare chi li mostra.
import { useQuery } from "@tanstack/react-query";
import { call } from "../api";

export type CriticalityLabel = { value: string; label: string };

export const CRITICALITY_VALUES = ["low", "medium", "high", "critical"] as const;

let labels: Record<string, string> = {};

/** Il nome dell'azienda per un valore di sistema, o il ripiego dato (il nome di sistema). */
export function critLabel(value: string, fallback: string): string {
  return labels[value] || fallback;
}

export const criticalityApi = {
  /** Legge i nomi e li mette nel deposito: chi arriva dopo li trova già (il menu li carica all'ingresso). */
  labels: async () => {
    const r = await call<{ items: CriticalityLabel[] }>("GET", "/architecture/criticality-labels");
    setCriticalityLabels(r.items);
    return r;
  },
  save: (items: CriticalityLabel[]) =>
    call<{ items: CriticalityLabel[] }>("PUT", "/architecture/criticality-labels", { items }),
};

/** Aggiorna il deposito dall'elenco ricevuto dal server (anche dopo un salvataggio). */
export function setCriticalityLabels(items: CriticalityLabel[]) {
  labels = Object.fromEntries(items.filter((i) => i.label).map((i) => [i.value, i.label]));
}

/** Carica i nomi (una volta, poi dalla cache) e li rende disponibili a critLabel. Va chiamato da chi li mostra. */
export function useCriticalityLabels(enabled = true) {
  const q = useQuery({ queryKey: ["criticality-labels"], queryFn: criticalityApi.labels, staleTime: 60_000, enabled });
  if (q.data) setCriticalityLabels(q.data.items);
  return q.data?.items ?? [];
}
