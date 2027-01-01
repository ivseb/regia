import { call, q } from "../http";

type Check = {
  approval_id?: string | null;
  mine?: boolean;
  day: number;
  due: string | null;
  ready: boolean | null;
  actual: number | null;
  evidence: string | null;
  decision: string | null;
  author: string | null;
  decider: string | null;
};
type Plan = {
  metric: string;
  source: string;
  unit: string;
  baseline: number;
  target: number;
  owner: string;
  owner_name: string;
  revision: number;
  start: string | null;
  origin: string;
  steps: Check[];
};
type Outcome = {
  formal: boolean;
  office: boolean;
  plan: Plan | null;
  production: string | null;
  created: string;
  can_plan: boolean;
  can_decide: boolean;
  admin: boolean;
};
type Reminder = {
  key: string;
  metric: string;
  day: number;
  due: string;
  review: boolean;
};
const outcomePath = (id: string) => `/elements/${q(id)}/outcome`;
export const benefitsApi = {
  read: (id: string) => call<Outcome>("GET", outcomePath(id)),
  update: (id: string, input: Record<string, unknown>) => call<Outcome>("POST", outcomePath(id), input),
  deadlines: () => call<{ items: Reminder[] }>("GET", "/portfolio/checkpoints"),
};
