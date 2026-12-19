import { call, q } from "./http";

export type SourceReader = { kind: "member" | "group"; id: string; name: string };
export type SourceBinding = {
  readers?: SourceReader[];
  repository: string;
  name: string;
  default: string;
  branch: string;
  enabled: boolean;
  revision: string;
  active: boolean;
};
export type Catalog = {
  readers?: Record<string, SourceReader[]>;
  items: SourceBinding[];
  configure: boolean;
  edit: boolean;
  discovery: boolean;
};
const path = (app: string) => `/devsecops/elements/${q(app)}/sources`;
export const applicationSourcesApi = {
  list: (app: string) => call<Catalog>("GET", path(app)),
  readers: (search: string) =>
    call<{ items: SourceReader[]; more: boolean }>(
      "GET",
      "/devsecops/github/source-candidates?scope=readers&q=" + q(search),
    ),
  candidates: (search: string) =>
    call<{ items: SourceBinding[]; more: boolean }>("GET", "/devsecops/github/source-candidates?q=" + q(search)),
  save: (app: string, item: SourceBinding, reason: string, link: boolean, remove: boolean) =>
    call<Catalog>("PUT", path(app), {
      repository: item.repository,
      public_url: item.repository ? "" : item.name,
      branch: item.branch.trim(),
      enabled: item.enabled && !remove,
      revision: item.revision,
      readers: item.readers?.map(({ id, kind }) => ({ id, kind })),
      reason,
      link,
      remove,
    }),
};
