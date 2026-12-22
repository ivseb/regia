import type { Me } from "../api";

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

/** Chi apre «Organi e sedute»: chi siede in un organo, chi amministra e chi legge tutta l'organizzazione. */
export function opensGovernance(me: Me | undefined): boolean {
  const t = me?.active_tenant;
  const perms = t?.permissions ?? [];
  return !!t?.committees || perms.includes("*") || perms.includes("tenant.admin") || readsWholeOrg(me);
}

/** Chi modifica gli elementi di tutta l'organizzazione: crea richieste, progetti e change. Chi modifica
 * solo nelle sue unità lavora sugli elementi che ci sono. */
export function writesWholeOrg(me: Me | undefined): boolean {
  const t = me?.active_tenant;
  const perms = t?.org_permissions ?? t?.permissions ?? [];
  return perms.includes("*") || perms.includes("element.write");
}

/** Chi apre richieste: chi modifica sull'organizzazione, o chi modifica in una società, divisione o
 * reparto (request_units), che sceglie l'unità responsabile. Il portale ha la sua strada. */
export function createsRequests(me: Me | undefined): boolean {
  return writesWholeOrg(me) || (me?.active_tenant?.request_units?.length ?? 0) > 0;
}
