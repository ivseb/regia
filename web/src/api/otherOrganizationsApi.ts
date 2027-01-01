import { call, queryString } from "../http";

type TodoElsewhere = { items: { tenant_id: string; total: number }[] };
type ElementOrganizations = { items: { tenant_id: string; name: string }[] };

// Entrambe le ricerche sono limitate alle organizzazioni attive di cui la persona è membro.
export const otherOrganizationsApi = {
  todo: () => call<TodoElsewhere>("GET", "/me/todo-elsewhere"),
  forElement: (key: string) => call<ElementOrganizations>("GET", `/me/where${queryString({ key })}`),
};
