// Lo sponsor di una richiesta nuova: finché la persona non sceglie, quello che suggerisce l'organigramma per l'unità che chiede.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { sponsorApi } from "../api/sponsorApi";
import { useMe } from "../shell";

/** Il responsabile suggerito per l'unità; niente se non c'è un'unità o nessuno adatto. */
export function useProposedSponsor(unit: string | undefined) {
  // Chi apre la richiesta non si propone da solo: la risposta cambia con la persona, anche durante una simulazione.
  const me = useMe().data?.active_tenant?.member_id;
  const found = useQuery({
    queryKey: ["demand-sponsor", me, unit],
    queryFn: () => sponsorApi.propose(unit!),
    enabled: !!unit,
    staleTime: 60_000,
  });
  return (unit && found.data?.proposal) || undefined;
}

export function useSponsor(unit: string | undefined) {
  const proposal = useProposedSponsor(unit);
  const [chosen, set] = useState<string>();
  return {
    /** Quello che si vede nel campo e che parte con la richiesta. */
    value: chosen ?? proposal?.member_id ?? "",
    /** Solo se l'ha scelto la persona. */
    chosen: chosen ?? "",
    set,
    /** Il suggerimento, finché la persona non lo cambia. */
    proposal: chosen === undefined ? proposal : undefined,
  };
}
