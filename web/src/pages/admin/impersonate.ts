// Simulare un utente (docs/impersonate-user.md): chi amministra entra nei panni di un'altra persona per
// mostrare che cosa vede e che cosa può fare. Qui stanno l'API e lo stato «finestra aperta», piccoli
// e caricati subito, così il menu, la barra e Persone e accessi la aprono; la finestra e la barra
// stanno in pages/admin/ImpersonateUser.tsx, caricato solo quando serve. Rispecchia internal/api/impersonate.go.
import { useSyncExternalStore } from "react";
import { call, type Me } from "../../api";

export type SimulateRole = { name: string; key?: string; via_group?: string; admin?: boolean };
export type SimulateObjectRole = { key: string; name: string; elements: number };
export type SimulateBody = { id: string; name: string; role: "chair" | "secretary" | "member" };
export type SimulateUnit = { name: string; role: "manager" | "finance_ref" | "member" };

/** Una persona che si può simulare, con ciò che serve a sceglierla. */
export type SimulatePerson = {
  member_id: string;
  display_name: string;
  email: string;
  member_type: string;
  admin: boolean;
  /** I profili di «Chi sei per Regia» (internal/api/roles.go), dal principale. */
  profiles: string[];
  roles: SimulateRole[];
  object_roles: SimulateObjectRole[];
  groups: string[];
  teams: string[];
  bodies: SimulateBody[];
  units: SimulateUnit[];
  supplier?: string;
  last_login_at: string | null;
  /** È la persona che si sta simulando adesso. */
  current: boolean;
};

export const simulateApi = {
  people: () => call<{ items: SimulatePerson[] }>("GET", "/admin/impersonation/people"),
  start: (input: { member_id: string; read_only: boolean }) => call<void>("POST", "/admin/impersonation", input),
  stop: () => call<void>("DELETE", "/admin/impersonation"),
};

/** Chi può aprire la finestra: chi amministra l'organizzazione, e chi sta già simulando (per cambiare persona). */
export function canSimulate(me: Me): boolean {
  if (me.impersonated_by) return !me.impersonated_by.read_only;
  const perms = me.active_tenant?.permissions ?? [];
  return perms.includes("*") || perms.includes("tenant.admin");
}

/** Finestra aperta, con la persona da mostrare già scelta (da Persone e accessi) se c'è. */
type OpenState = { member?: string } | null;
let state: OpenState = null;
const listeners = new Set<() => void>();

function set(next: OpenState) {
  state = next;
  for (const l of listeners) l();
}

export function openSimulate(member?: string) {
  set({ member });
}

export function closeSimulate() {
  set(null);
}

export function useSimulateOpen(): OpenState {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => state,
  );
}
