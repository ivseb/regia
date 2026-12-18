import type { Me } from "./api";
import type { StepKey, AvvioState } from "./setupApi";
import { pathOn } from "./modules";

/** Dove porta ogni passo. */
export const STEP_LINK: Record<StepKey, { to: string; search?: Record<string, string> }> = {
  organizzazione: { to: "/profilo" },
  moduli: { to: "/configurazione/moduli" },
  persone: { to: "/configurazione/persone" },
  team: { to: "/tempo/team" },
  spazi: { to: "/documenti" },
  processo: { to: "/processi" },
  valutazioni: { to: "/configurazione/valutazioni" },
  organi: { to: "/governance" },
  norme: { to: "/conformita", search: { tab: "cataloghi" } },
  codice: { to: "/devsecops/vulnerabilita/prepara" },
  richiesta: { to: "/richieste/nuova" },
};

export function currentSteps(me: Me | undefined, state: AvvioState) {
  const steps = state.steps.filter((st) => !st.not_needed && pathOn(me, STEP_LINK[st.key].to));
  return { ...state, steps, total: steps.length, done: steps.filter((st) => st.done).length };
}
