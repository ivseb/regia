// Rilievi inseriti a mano tra le vulnerabilità: quelli di un penetration test o di un audit,
// che nessuno scanner trova (internal/modules/devsecops/vulnmanual.go).
import { call } from "./api";
import type { Detail, Sev } from "./vulnApi";

export type ManualKind = "pentest" | "audit" | "other";
export const MANUAL_KINDS: ManualKind[] = ["pentest", "audit", "other"];

/** La parte che solo un rilievo a mano ha (campo `manual` del dettaglio). */
export type ManualInfo = { kind: string; description: string; reporter: string; created_by: string };

export type ManualFindingInput = {
  application: string;
  kind: ManualKind;
  title: string;
  severity: Sev;
  reference: string;
  description: string;
  reporter: string;
  url: string;
  found_at: string;
};

export const rilieviApi = {
  create: (b: ManualFindingInput) => call<Detail>("POST", "/devsecops/vuln/manual", b),
};
