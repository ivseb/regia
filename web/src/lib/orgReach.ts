import type { Me } from "../api";
import type { ChartSource } from "./charts";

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

/** Chi apre richieste in tutta l'organizzazione, senza dover scegliere una delle sue unità. */
export function opensRequestsAnywhere(me: Me | undefined): boolean {
  const t = me?.active_tenant;
  return writesWholeOrg(me) || (t?.org_permissions ?? t?.permissions ?? []).includes("request.open");
}

/** Chi apre richieste: in tutta l'organizzazione, o in una società, divisione o reparto dove modifica o di cui fa
 * parte (request_units), e allora sceglie l'unità responsabile. Il portale ha la sua strada. */
export function createsRequests(me: Me | undefined): boolean {
  return opensRequestsAnywhere(me) || (me?.active_tenant?.request_units?.length ?? 0) > 0;
}

/** Le fonti di «Crea grafico» che il server apre a chi guarda. I progetti si contano anche nella sola propria unità;
 * rilasci e ore, come le loro pagine, li conta solo chi legge tutta l'organizzazione. */
export function readsChartSource(me: Me | undefined, source: ChartSource): boolean {
  if (source === "releases" || source === "hours") return readsWholeOrg(me);
  if (source !== "projects") return true;
  const perms = me?.active_tenant?.permissions ?? [];
  return perms.includes("*") || perms.includes("element.read");
}

/** Chi vede tariffe e costi in tutta l'organizzazione. */
export function readsCosts(me: Me | undefined): boolean {
  const t = me?.active_tenant;
  const perms = t?.org_permissions ?? t?.permissions ?? [];
  return perms.includes("*") || perms.includes("finance.read");
}
