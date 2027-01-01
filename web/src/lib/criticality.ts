// Le etichette dell’organizzazione cambiano solo i nomi mostrati a schermo.
// SLA e regole delle vulnerabilità continuano a usare i valori di sistema.
import { useQuery } from "@tanstack/react-query";
import { criticalityApi as client, type CriticalityLabel } from "../api/criticalityApi";

export type { CriticalityLabel } from "../api/criticalityApi";

export const CRITICALITY_VALUES = ["low", "medium", "high", "critical"] as const;

let labels: Record<string, string> = {};

/** Il nome dell'azienda per un valore di sistema, o il ripiego dato (il nome di sistema). */
export function critLabel(value: string, fallback: string): string {
  return labels[value] || fallback;
}

// Anche chi legge le etichette dalla configurazione aggiorna i nomi usati da CRITICALITY e CRIT_NAME.
export const criticalityApi = {
  ...client,
  labels: async () => {
    const result = await client.labels();
    setCriticalityLabels(result.items);
    return result;
  },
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
