import type { Capability } from "../../api/eaApi";

/** La ricerca promette capability, percorso e applicazione: di questa guarda il nome, non solo il codice. */
export const capabilityMatches = (
  c: Pick<Capability, "key" | "name" | "code" | "path" | "applications">,
  term: string,
) =>
  [c.key, c.name, c.code, ...c.path, ...c.applications.flatMap((a) => [a.code, a.name])]
    .join(" ")
    .toLowerCase()
    .includes(term.trim().toLowerCase());
