// La fase corrente del piano: un solo calcolo per la testata del progetto, la Panoramica e il portale (che ha solo
// i pochi dati che servono, non la fase intera).

/** Quanto serve di una fase per dire qual è quella corrente. */
export type FaseDelPiano = { ordinal: number; gate_enabled: boolean; gate_status: string; progress: number };

/** La fase corrente del piano: la prima non ancora chiusa. Chiusa è la fase con il cancello approvato, o senza
 * cancello e finita al 100%; anche una fase prima di un cancello approvato è alle spalle. */
export function currentPhase<T extends FaseDelPiano>(phases: T[]): T | null {
  const sorted = [...phases].sort((a, b) => a.ordinal - b.ordinal);
  let lastApproved = -1;
  sorted.forEach((p, i) => {
    if (p.gate_enabled && p.gate_status === "approved") lastApproved = i;
  });
  const open = sorted.find((p, i) => i > lastApproved && !(!p.gate_enabled && p.progress >= 100));
  return open ?? null;
}
