// Che cosa si perde eliminando un collegamento con uno strumento esterno: i numeri sono quelli che la pagina ha già letto.
import { tr } from "../../i18n/core.ts";

export type IntegrationContents = {
  kind: "repositories" | "projects" | "units" | "services";
  links: { total: number; confirmed: number };
  /** Ciò che è stato letto e vive solo con il collegamento. */
  read?: { test_sets?: number; runs?: number; defects?: number; changes?: number; incidents?: number };
};

export function integrationLosses(c: IntegrationContents): string[] {
  const line = (key: Parameters<typeof tr>[0], count = 0) => (count > 0 ? [tr(key, { count })] : []);
  return [
    ...line(`connections.delete.${c.kind}`, c.links.total),
    ...line("connections.delete.links", c.links.confirmed),
    ...line("connections.delete.testSets", c.read?.test_sets),
    ...line("connections.delete.runs", c.read?.runs),
    ...line("connections.delete.defects", c.read?.defects),
    ...line("connections.delete.changes", c.read?.changes),
    ...line("connections.delete.incidents", c.read?.incidents),
  ];
}
