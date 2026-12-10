// La regola «Chi approva» dei documenti controllati (fase «In revisione» del tipo documento): quale è, come si firma
// (tutti o uno) e chi la amministra. Serve alla finestra «Documento controllato» (K1) e alla firma in attesa (L9).
import { useQuery } from "@tanstack/react-query";
import { chiApprovaApi } from "../chiApprovaApi";

export type RegolaDocumenti = {
  id: string;
  /** Chi guarda può cambiarla: solo a lui si offre il collegamento a «Chi approva». */
  canEdit: boolean;
  /** Come si firma: tutti, uno solo, o dipende dal passo. */
  mode: "all" | "any" | "mixed";
  /** Chi amministra la regola (nomi di persone, ruoli o gruppi), per «rivolgiti a …». */
  managers: string[];
};

export function useRegolaDocumenti() {
  return useQuery({
    queryKey: ["chi-approva", "regola-documenti-controllati"],
    staleTime: 60_000,
    retry: false,
    queryFn: async (): Promise<RegolaDocumenti | null> => {
      const l = await chiApprovaApi.list({ area: "kb_document" });
      const p = l.items.find((i) => i.stage.toLowerCase() === "in revisione") ?? l.items[0];
      if (!p) return null;
      const det = await chiApprovaApi.get(p.id);
      const steps = det.rules.rules.flatMap((r) => r.steps);
      const modes = new Set(steps.map((s) => (s.mode === "any" ? "any" : "all")));
      const mode: RegolaDocumenti["mode"] = modes.size > 1 ? "mixed" : modes.has("any") ? "any" : "all";
      return { id: p.id, canEdit: p.can_edit, mode, managers: (p.managed_by ?? []).map((m) => m.name).filter(Boolean) };
    },
  });
}
