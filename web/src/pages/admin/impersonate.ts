// Lo stato della finestra è condiviso tra il menu e la barra della simulazione.
import { useSyncExternalStore } from "react";
import type { Me } from "../../api";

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
