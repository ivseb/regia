// Responsabili della configurazione: tipi e regole pure (nessuna chiamata di rete), usate anche dal menu
// (nav.ts) e dall'indice delle impostazioni (configHub/configIndex.ts), che girano nei test senza il resto dell'app.
import type { Me } from "../../api";

export type ConfigArea =
  | "processes"
  | "reviews"
  | "requirements"
  | "devsecops"
  | "approvals"
  | "portal"
  | "governance"
  | "organization"
  // Conformità, rischi, continuità e documenti (aree intere).
  | "compliance"
  | "risks"
  | "continuity"
  | "documents";
export type ConfigKind =
  | "process"
  | "review_template"
  | "review_type"
  | "requirements_catalog"
  | "approval_policy"
  | "portal_entry"
  | "governance_body";

/** Le aree nell'ordine in cui si mostrano. */
export const CONFIG_AREAS: ConfigArea[] = [
  "processes",
  "reviews",
  "requirements",
  "devsecops",
  "approvals",
  "portal",
  "governance",
  "organization",
  "compliance",
  "risks",
  "continuity",
  "documents",
];
/** Tipi di oggetto per area (DevSecOps: solo l'area intera). */
export const AREA_KINDS: Record<ConfigArea, ConfigKind[]> = {
  processes: ["process"],
  reviews: ["review_template", "review_type"],
  requirements: ["requirements_catalog"],
  devsecops: [],
  approvals: ["approval_policy"],
  portal: ["portal_entry"],
  governance: ["governance_body"],
  organization: [],
  compliance: [],
  risks: [],
  continuity: [],
  documents: [],
};

export type ConfigObject = { area: ConfigArea; kind: ConfigKind | ""; key: string; name: string };
/** Cosa la persona gestisce in un'area: tutta (`all`) o solo alcuni oggetti. */
export type ConfigMineArea = { area: ConfigArea; all: boolean; objects: ConfigObject[] };

export type ConfigOwner = {
  id: string;
  area: ConfigArea;
  kind: ConfigKind | "";
  key: string;
  object_name: string;
  group_id: string | null;
  group: string | null;
  member_id: string | null;
  member: string | null;
  holder_unit_id: string | null;
  unit: string | null;
  /** Quante persone ha il gruppo (1 per una persona). */
  people: number;
  note: string | null;
  created_at: string;
  created_by: string | null;
  /** Responsabile del team valutatore: non è un'assegnazione, vale in automatico. */
  implicit?: boolean;
};

/** Chi gestisce un oggetto: i suoi responsabili e quelli dell'area intera. */
export function ownersOf(
  items: ConfigOwner[] | undefined,
  area: ConfigArea,
  kind: ConfigKind,
  key: string,
): ConfigOwner[] {
  return (items ?? []).filter((o) => o.area === area && (o.kind === "" || (o.kind === kind && o.key === key)));
}

/** Il permesso che dà tutta l'area (le approvazioni dipendono dall'iter: nessuno). */
const AREA_PERM: Record<ConfigArea, string> = {
  processes: "process.admin",
  reviews: "process.admin",
  requirements: "requirements.admin",
  devsecops: "devsecops.admin",
  approvals: "",
  portal: "portfolio.admin",
  governance: "portfolio.admin",
  organization: "finance.write",
  compliance: "grc.admin",
  risks: "risk.admin",
  continuity: "continuity.admin",
  documents: "",
};

/** La persona gestisce tutta l'area (permesso d'area o incarico sull'area intera). */
export function managesAll(me: Me | undefined | null, area: ConfigArea): boolean {
  const t = me?.active_tenant;
  if (!t) return false;
  const perms = t.permissions;
  if (perms.includes("*") || perms.includes("tenant.admin") || (AREA_PERM[area] && perms.includes(AREA_PERM[area])))
    return true;
  return (t.config ?? []).some((a) => a.area === area && a.all);
}

/** La persona ha almeno una delega nell'area: vede la voce di menu e l'elenco. */
export function managesAny(me: Me | undefined | null, area: ConfigArea): boolean {
  const t = me?.active_tenant;
  if (!t) return false;
  return (t.config ?? []).some((a) => a.area === area);
}

/** Aree con una delega, nell'ordine dell'indice (chi amministra non ne ha: vede tutto). */
export function myAreas(me: Me | undefined | null): ConfigMineArea[] {
  const list = (me?.active_tenant?.config ?? []) as ConfigMineArea[];
  return list.slice().sort((a, b) => CONFIG_AREAS.indexOf(a.area) - CONFIG_AREAS.indexOf(b.area));
}
