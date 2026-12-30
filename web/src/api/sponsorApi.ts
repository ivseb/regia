// Lo sponsor che l'organigramma suggerisce per una richiesta nuova (internal/api/demand/sponsor.go).
import { call, q } from "../http";

/** Il responsabile suggerito e l'unità di cui risponde. */
export type ProposedSponsor = { member_id: string; name: string; unit: string };

export const sponsorApi = {
  propose: (unit: string) => call<{ proposal: ProposedSponsor | null }>("GET", `/demand/sponsor?unit=${q(unit)}`),
};
