// Letture per modulo (internal/platform/rbac/letture.go): rischi, incidenti, fornitori ICT con i contratti e
// vulnerabilità hanno un permesso di lettura proprio. Il server decide sempre; qui si sceglie che cosa mostrare.
export type ModuleRead = "risk.read" | "incident.read" | "provider.read" | "vuln.read";

/** La persona legge il modulo: ha il permesso, o amministra l'organizzazione. */
export function reads(perms: string[], perm: ModuleRead): boolean {
  return perms.includes("*") || perms.includes("tenant.admin") || perms.includes(perm);
}

/** «Rischi e incidenti» ha qualcosa da mostrare: uno dei tre registri, o la possibilità di segnalare. */
export function seesRiskArea(perms: string[]): boolean {
  return (
    reads(perms, "risk.read") ||
    reads(perms, "incident.read") ||
    reads(perms, "provider.read") ||
    perms.includes("risk.report")
  );
}
