import { call, q } from "../http";

type Impact = { key: string; id: string; title: string; note: string; included: boolean; packages: string[] };
type Trace = { items: Impact[]; minutes: number; actual: number; estimate: number | null; currency: string };
const impactPath = (project: string) => `/projects/${q(project)}/impact-links`;
export const impactLinksApi = {
  read: (project: string) => call<Trace>("GET", impactPath(project)),
  update: (project: string, input: { package: string; impact: string; remove: boolean }) =>
    call<Trace>("PUT", impactPath(project), input),
};
