// Le letture delle quattro viste e che cosa rileggere dopo una modifica.
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { aiApi } from "../../api/aiApi";
import { reachApi } from "../../api/reachApi";

export const usePlatforms = () => useQuery({ queryKey: ["reach", "platforms"], queryFn: reachApi.platforms });
export const useProtections = (enabled = true) =>
  useQuery({ queryKey: ["reach", "protections"], queryFn: reachApi.protections, enabled });

/** Una modifica qui cambia priorità e scadenze ovunque si leggano. */
export function useReload() {
  const qc = useQueryClient();
  return () => {
    for (const k of ["reach", "posture", "devsecops", "vuln", "todo"]) void qc.invalidateQueries({ queryKey: [k] });
  };
}

/** Vero se si può chiedere un consiglio: AI accesa, modello pronto, spesa sotto il tetto. */
export function useAdviceReady(): boolean {
  const s = useQuery({ queryKey: ["ai-status"], queryFn: aiApi.status, staleTime: 60_000, retry: false }).data;
  return !!s?.enabled && !!s.ready && !!s.features?.summaries && s.budget.state !== "blocked";
}
