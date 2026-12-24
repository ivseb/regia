import type { Me } from "../../api";
import type { IssueCode, SetupState, SetupStep, StepKey, TappaKey } from "../../api/setupApi";
import { pathOn } from "../../modules";

export type Destination = { to: string; search?: Record<string, string> };

/** Dove porta ogni passo; la prova si fa nella pagina stessa. */
export const STEP_LINK: Record<StepKey, Destination> = {
  start: { to: "/settings/setup", search: { tab: "start" } },
  modules: { to: "/settings/modules" },
  people: { to: "/settings/people" },
  team: { to: "/settings/organization" },
  advice: { to: "/settings/organization", search: { show: "advice" } },
  bodies: { to: "/governance" },
  budget: { to: "/finance" },
  regulations: { to: "/compliance", search: { tab: "catalogs" } },
  code: { to: "/devsecops/vulnerabilities/prepare" },
  trial: { to: "/settings/setup" },
};

/** La destinazione tiene conto di che cosa manca: compiti scoperti e norme da verificare hanno la loro pagina. */
export function stepLink(st: SetupStep, start: string): Destination {
  if (st.key === "start" && start && start !== "empty") return { to: "/settings/setup", search: { tab: "applied" } };
  if (st.reason === "uncovered_roles") return { to: "/settings/people", search: { tab: "duties" } };
  if (st.reason === "no_teams") return { to: "/time/team" };
  if (st.reason === "unverified") return { to: "/settings/setup", search: { tab: "applied" } };
  return STEP_LINK[st.key];
}

/** Passi che si possono mettere da parte con «Per ora va bene così» (l'elenco lo controlla il server). */
export const SKIPPABLE: StepKey[] = ["modules", "team", "advice", "bodies", "budget", "regulations", "code"];

/** Passo sotto cui si mostrano le incoerenze di ogni area. */
export const AREA_STEP: Record<TappaKey, StepKey | null> = {
  people: "people",
  team: "team",
  spaces: "team",
  processes: "bodies",
  assessments: "bodies",
  modules: null,
};

/** Dove si sistema ogni incoerenza. */
export const ISSUE_LINK: Record<IssueCode, Destination> = {
  team_without_members: { to: "/time/team" },
  team_without_space: { to: "/time/team" },
  process_not_published: { to: "/processes" },
  starter_process: { to: "/processes" },
  assessment_team_without_members: { to: "/settings/organization", search: { show: "advice" } },
  assessment_without_rule: { to: "/settings/assessments", search: { tab: "types" } },
  missing_assessment_rule: { to: "/processes" },
  approval_without_policy: { to: "/processes" },
  space_without_owner: { to: "/documents" },
  team_space_without_contact: { to: "/time/team" },
  uncovered_roles: { to: "/settings/people", search: { tab: "duties" } },
};

export function currentSteps(me: Me | undefined, state: SetupState) {
  const steps = state.steps.filter((st) => !st.not_needed && pathOn(me, STEP_LINK[st.key].to));
  return { ...state, steps, total: steps.length, done: steps.filter((st) => st.done).length };
}
