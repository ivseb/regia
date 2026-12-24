// Da dove si comincia quando non c'è ancora nessuna applicazione: dipende da chi guarda e dai moduli accesi.
import type { Me } from "../api/index.ts";
import { moduleOn, pathVisible } from "../modules.ts";

const holds = (me: Me, ...wanted: string[]) => {
  const perms = me.active_tenant?.permissions ?? [];
  return perms.includes("*") || wanted.some((p) => perms.includes(p));
};

/**
 * register: può registrarla adesso; enable: il catalogo è un modulo spento e chi guarda può accenderlo; ask: tocca a
 * qualcun altro. Così nessun pulsante porta a un rifiuto.
 */
export type FirstStep = "register" | "enable" | "ask";

export function firstStep(me: Me): FirstStep {
  if (!moduleOn(me, "architecture")) return holds(me, "tenant.admin") ? "enable" : "ask";
  return holds(me, "architecture.write") && pathVisible(me, "/architecture") ? "register" : "ask";
}

/** Chi può indicare il referente di un team (stessa regola del server), se la pagina dei team è aperta. */
export function namesContacts(me: Me): boolean {
  return holds(me, "architecture.write", "tenant.admin") && pathVisible(me, "/time/team");
}
