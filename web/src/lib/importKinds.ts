// Che cosa può importare una persona con i suoi permessi. Il server controlla di nuovo a ogni invio.
import type { CsvKind } from "../configHub/csvModels";

export const IMPORT_KINDS: CsvKind[] = ["work", "applications", "costs", "organization", "groups"];

const NEED: Record<CsvKind, string[]> = {
  work: ["tenant.admin"],
  applications: ["architecture.write", "tenant.admin"],
  costs: ["finance.write", "tenant.admin"],
  organization: ["finance.write", "tenant.admin"],
  groups: ["tenant.admin"],
};

export function importKinds(perms: string[]): CsvKind[] {
  return IMPORT_KINDS.filter((k) => perms.includes("*") || NEED[k].some((p) => perms.includes(p)));
}

/** L'importazione da aprire: quella chiesta se è permessa, altrimenti la prima; niente se non se ne può fare nessuna. */
export function openedImport(perms: string[], asked?: CsvKind): CsvKind | undefined {
  const kinds = importKinds(perms);
  return asked && kinds.includes(asked) ? asked : kinds[0];
}
