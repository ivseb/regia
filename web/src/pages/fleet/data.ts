import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { fleetApi } from "../../api/fleetApi";
import { reads } from "../../lib/reads";
import { useMe } from "../../shell";

/** Le applicazioni di chi guarda: chi non legge le vulnerabilità ha quelle dei team di cui è referente. */
export function useFleet(application?: string) {
  const tenant = useMe().data?.active_tenant;
  const all = reads(tenant?.permissions ?? [], "vuln.read");
  return useQuery({
    queryKey: ["posture", "fleet", application ?? "", all],
    queryFn: () => fleetApi.list({ application, mine: !all }),
    enabled: all || !!tenant?.leads_team,
    placeholderData: keepPreviousData,
  });
}
