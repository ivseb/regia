import { useQuery } from "@tanstack/react-query";
import { testingApi } from "../../api/testingApi";
import { reportsOf } from "../../api/reportApi";
import type { TabKey } from "./ElementPage";

/**
 * Le schede di un progetto che non hanno ancora niente: gli status report finché non ce n'è uno (chi li scrive le trova
 * comunque) e la tracciabilità finché mancano requisiti e lavoro da coprire. Finché la risposta non arriva la scheda resta.
 */
export function useEmptyProjectTabs(refKey: string, isProject: boolean, testingOn: boolean) {
  const reports = useQuery({
    queryKey: ["status-reports", refKey],
    queryFn: () => reportsOf("project").list(refKey),
    enabled: isProject,
    retry: false,
  });
  const trace = useQuery({
    queryKey: ["testing", "traceability", refKey, false, false],
    queryFn: () => testingApi.traceability(refKey),
    enabled: isProject && testingOn,
    staleTime: 60_000,
    retry: false,
  });
  return {
    status: !!reports.data && !reports.data.can_edit && reports.data.items.length === 0,
    traceability: trace.data?.summary.total === 0,
  } satisfies Partial<Record<TabKey, boolean>>;
}
