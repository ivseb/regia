import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { actionsApi } from "../../api/actionsApi";
import { reads } from "../../lib/reads";
import { useMe } from "../../shell";

/** Le azioni che chi guarda può vedere: chi non legge le vulnerabilità ha quelle dei team di cui è referente. */
export function useActions(f: { application?: string; mine?: boolean } = {}) {
  const tenant = useMe().data?.active_tenant;
  const all = reads(tenant?.permissions ?? [], "vuln.read");
  const mine = !!f.mine || !all;
  return useQuery({
    queryKey: ["posture", "actions", f.application ?? "", mine],
    queryFn: () => actionsApi.list({ application: f.application, mine }),
    enabled: all || !!tenant?.leads_team,
    placeholderData: keepPreviousData,
  });
}
