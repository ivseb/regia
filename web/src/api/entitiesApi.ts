import { call, q, queryString } from "../http";

const paths = {
  member: "/members",
  group: "/groups",
  team: "/teams",
  unit: "/org-units",
  application: "/architecture/applications",
  supplier: "/ict/providers",
  // Chi collega un rischio a un progetto può non avere accesso al registro completo.
  risk: "/risks/linkable",
};

export type EntityCollection = keyof typeof paths;

/** I campi usati dal selettore variano in base all'elenco interrogato. */
export type EntitySummary = {
  id: string;
  name?: string;
  display_name?: string;
  member_type?: string;
  email?: string;
  code?: string;
  key?: string;
  title?: string;
};

type EntityList = { items: EntitySummary[] };

export const entitiesApi = {
  search: (kind: EntityCollection, text: string, limit: number) =>
    call<EntityList>("GET", `${paths[kind]}?q=${q(text.trim())}&limit=${limit}`),
  byIds: (kind: EntityCollection, ids: string[]) =>
    call<EntityList>("GET", `${paths[kind]}${queryString({ ids: ids.join(","), limit: ids.length })}`),
};
