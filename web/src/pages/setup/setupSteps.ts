import type { Me } from "../../api";
import type { StepKey, SetupState } from "../../api/setupApi";
import { pathOn } from "../../modules";

/** Dove porta ogni passo. */
export const STEP_LINK: Record<StepKey, { to: string; search?: Record<string, string> }> = {
  organization: { to: "/profile" },
  modules: { to: "/settings/modules" },
  people: { to: "/settings/people" },
  team: { to: "/time/team" },
  spaces: { to: "/documents" },
  process: { to: "/processes" },
  assessments: { to: "/settings/assessments" },
  bodies: { to: "/governance" },
  regulations: { to: "/compliance", search: { tab: "catalogs" } },
  code: { to: "/devsecops/vulnerabilities/prepare" },
  request: { to: "/requests/new" },
};

export function currentSteps(me: Me | undefined, state: SetupState) {
  const steps = state.steps.filter((st) => !st.not_needed && pathOn(me, STEP_LINK[st.key].to));
  return { ...state, steps, total: steps.length, done: steps.filter((st) => st.done).length };
}
