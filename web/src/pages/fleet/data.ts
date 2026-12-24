import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { fleetApi } from "../../api/fleetApi";
import { reads } from "../../lib/reads";
import { useMe } from "../../shell";

/** Il server risponde sulla sicurezza a chi legge le vulnerabilità e a chi è referente di un team; agli altri rifiuta. */
export function useSeesFleet(): boolean {
  const tenant = useMe().data?.active_tenant;
  return reads(tenant?.permissions ?? [], "vuln.read") || !!tenant?.leads_team;
}

/**
 * Le applicazioni di chi guarda: chi non legge le vulnerabilità ha quelle dei team di cui è referente. Se non è referente
 * di nessuno la domanda non parte: chi mostra l'attesa guardi isLoading, perché isPending resta vero per sempre.
 */
export function useFleet(application?: string) {
  const tenant = useMe().data?.active_tenant;
  const all = reads(tenant?.permissions ?? [], "vuln.read");
  return useQuery({
    queryKey: ["posture", "fleet", application ?? "", all],
    queryFn: () => fleetApi.list({ application, mine: !all }),
    enabled: useSeesFleet(),
    placeholderData: keepPreviousData,
  });
}
