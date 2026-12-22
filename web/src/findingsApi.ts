// Rilievi inseriti a mano tra le vulnerabilità: quelli di un penetration test o di un audit,
// che nessuno scanner trova (internal/modules/devsecops/vulns/vulnmanual.go).
import { call } from "./api";
import type { Detail, Sev } from "./vulnApi";

export type ManualKind = "pentest" | "audit" | "other";
export const MANUAL_KINDS: ManualKind[] = ["pentest", "audit", "other"];

/** La parte che solo un rilievo a mano ha (campo `manual` del dettaglio). */
export type ManualInfo = {
  kind: string;
  description: string;
  reporter: string;
  created_by: string;
  from_test?: boolean;
  test_applications?: string[];
};

/** I campi corretti di un rilievo a mano: quelli non indicati restano (PATCH /devsecops/vuln/manual/{id}). */
export type ManualFindingUpdate = { title?: string; severity?: Sev; description?: string; application?: string };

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

export const findingsApi = {
  create: (b: ManualFindingInput) => call<Detail>("POST", "/devsecops/vuln/manual", b),
  update: (id: string, b: ManualFindingUpdate) =>
    call<Detail>("PATCH", `/devsecops/vuln/manual/${encodeURIComponent(id)}`, b),
};
