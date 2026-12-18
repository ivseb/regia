// Client dei sostituti per assenza (internal/api/delegations.go, docs/sviluppo/sostituti.md): le mie
// assenze e chi sostituisco, nomina e revoca; per chi amministra le persone, le stesse cose di un'altra
// persona.
import { call } from "./api";
import { fmtDate } from "./i18n/format";

const q = encodeURIComponent;

/** Un giorno AAAA-MM-GG nella lingua corrente, senza passare dal fuso UTC. */
export function dayText(iso: string): string {
  const [y, m, d] = iso.split("-").map(Number);
  return y && m && d ? fmtDate(new Date(y, m - 1, d)) : iso;
}

export type DelegationScope = "approvals" | "all";

export type Delegation = {
  id: string;
  from_member_id: string;
  from_name: string;
  to_member_id: string;
  to_name: string;
  scope: DelegationScope;
  valid_from: string;
  valid_to: string;
  /** Primo e ultimo giorno (AAAA-MM-GG) nel fuso dell'organizzazione. */
  from_date: string;
  to_date: string;
  note: string | null;
  /** Nome di chi l'ha nominato, se non è la persona che si assenta. */
  created_by: string | null;
  created_at: string | null;
  status: "future" | "active" | "past";
};

export type DelegationList = { absences: Delegation[]; substituting: Delegation[] };

export type NewDelegation = { to_member_id: string; scope: DelegationScope; from: string; to: string; note?: string };

export type DelegationWarning = { code: string; text: string; params: Record<string, string | number> };

/** Base della persona: le mie (memberId assente) o quelle di un'altra persona. */
const base = (memberId?: string) => (memberId ? `/members/${q(memberId)}/delegations` : "/me/delegations");

export const sostitutiApi = {
  list: (memberId?: string) => call<DelegationList>("GET", base(memberId)),
  create: (memberId: string | undefined, input: NewDelegation) =>
    call<{ delegation: Delegation; warnings: DelegationWarning[] }>("POST", base(memberId), input),
  revoke: (memberId: string | undefined, id: string) => call<void>("DELETE", `${base(memberId)}/${q(id)}`),
  /** Prima di salvare: il sostituto scelto decide già passi delle stesse approvazioni (avviso «shared_iter»). */
  check: (memberId: string | undefined, to: string) =>
    call<{ warnings: DelegationWarning[] }>("GET", `${base(memberId)}/check?to=${q(to)}`),
};
