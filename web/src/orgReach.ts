import type { Me } from "./api";

/**
 * Chi legge tutta l'organizzazione, non solo alcune unità. Le pagine che contano o confrontano tutto il
 * portafoglio (graduatoria e plafond, campagne, sedute degli organi) sono solo per lui: per gli altri il
 * server le rifiuta, e un elenco ristretto al perimetro darebbe totali e posizioni sbagliati.
 */
export function readsWholeOrg(me: Me | undefined): boolean {
  const t = me?.active_tenant;
  const perms = t?.org_permissions ?? t?.permissions ?? [];
  return perms.includes("*") || perms.includes("element.read");
}
