import type { Me } from "./api";
import type { StepKey, AvvioState } from "./setupApi";
import { pathOn } from "./modules";

/** Dove porta ogni passo. */
export const STEP_LINK: Record<StepKey, { to: string; search?: Record<string, string> }> = {
  organizzazione: { to: "/profile" },
  moduli: { to: "/settings/modules" },
  persone: { to: "/settings/people" },
  team: { to: "/time/team" },
  spazi: { to: "/documents" },
  processo: { to: "/processes" },
  valutazioni: { to: "/settings/assessments" },
  organi: { to: "/governance" },
  norme: { to: "/compliance", search: { tab: "cataloghi" } },
  codice: { to: "/devsecops/vulnerabilities/prepare" },
  richiesta: { to: "/requests/new" },
};

export function currentSteps(me: Me | undefined, state: AvvioState) {
  const steps = state.steps.filter((st) => !st.not_needed && pathOn(me, STEP_LINK[st.key].to));
  return { ...state, steps, total: steps.length, done: steps.filter((st) => st.done).length };
}
