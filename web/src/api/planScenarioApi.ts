import { call, q } from "../http";

export type Step = { title: string; effort: number; after: number; milestone: boolean; reason?: string };
type Suggestion = { steps: Step[]; advice: string };
export type Preview = {
  fingerprint: string;
  finish: string;
  late: number;
  outside: boolean;
  capacity: number;
  lines: {
    title: string;
    start: string;
    end: string;
    original_start?: string;
    original_end?: string;
    overlap?: boolean;
  }[];
};

type Scenario = { move?: string; days: number } | { steps: Step[]; from: string; phase: string; parent: string };
const planPath = (ref: string) => `/projects/${q(ref)}/plan`;
export const planScenarioApi = {
  suggest: (ref: string, input: { goal: string; consent: boolean; scenario: Scenario }, signal: AbortSignal) =>
    call<Suggestion>("POST", planPath(ref) + "/suggest", input, undefined, signal),
  compute: (ref: string, scenario: Scenario, confirm?: string) =>
    call<Preview>("POST", planPath(ref) + "/scenario", { scenario, confirm }),
};
