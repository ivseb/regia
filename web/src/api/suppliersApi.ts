// Fornitori delegati e perimetro per applicazione (internal/api/suppliers/suppliers.go, migrazione 0231).
// Gestione (Configurazione → Fornitori e affidamenti), riga «Affidata a…» della scheda
// dell'applicazione e portale del fornitore (/supplier). Il portale chiama solo le API che il
// server lascia passare alle persone dei fornitori: /supplier-portal, notifiche e profilo.
import { call, q } from "./";
import type { OneTimeLink } from "./adminApi";
import type { BulkResult, Detail, Item } from "./vulnApi";

export type Supplier = {
  id: string;
  name: string;
  note: string;
  archived: boolean;
  created_at: string;
  people: number;
  active_applications: number;
  next_end: string | null;
};

export type SupplierPerson = { id: string; display_name: string; email: string; status: string };

export type AssignmentState = "active" | "scheduled" | "expired" | "revoked";

export type Assignment = {
  id: string;
  supplier_id: string;
  supplier: string;
  application_id: string;
  application_key: string;
  application: string;
  starts_on: string;
  ends_on: string;
  note: string;
  granted_by: string | null;
  created_at: string;
  revoked_at: string | null;
  revoked_by: string | null;
  revoke_note: string;
  state: AssignmentState;
};

export type SupplierDetail = { supplier: Supplier; people: SupplierPerson[]; assignments: Assignment[] };

export type NewSupplierMember = { email: string; display_name: string; mode: "invite" | "create" };
export type AddedMember = { member_id: string; new_account: boolean; link: OneTimeLink | null; emailed: boolean };

export type PortalApp = {
  id: string;
  key: string;
  title: string;
  criticality: string | null;
  team: string | null;
  ends_on: string;
  critical: number;
  high: number;
  medium: number;
  low: number;
  overdue: number;
  next_due: string | null;
};

export type Portal = { supplier: string | null; applications: PortalApp[] };

export type PortalAction = "take" | "start" | "resolve";

export const providersApi = {
  list: () => call<{ items: Supplier[] }>("GET", "/suppliers"),
  create: (b: { name: string; note: string }) => call<Supplier>("POST", "/suppliers", b),
  get: (id: string) => call<SupplierDetail>("GET", `/suppliers/${q(id)}`),
  update: (id: string, b: { name?: string; note?: string; archived?: boolean }) =>
    call<Supplier>("PATCH", `/suppliers/${q(id)}`, b),
  addMember: (id: string, b: NewSupplierMember) => call<AddedMember>("POST", `/suppliers/${q(id)}/members`, b),
  assign: (id: string, b: { application: string; ends_on: string; starts_on?: string; note?: string }) =>
    call<Assignment>("POST", `/suppliers/${q(id)}/assignments`, b),
  revoke: (id: string, note: string) => call<Assignment>("POST", `/supplier-assignments/${q(id)}/revoke`, { note }),
  ofApplication: (key: string) =>
    call<{ items: Assignment[]; can_manage: boolean }>("GET", `/supplier-assignments?application=${q(key)}`),

  portal: () => call<Portal>("GET", "/supplier-portal"),
  /** Una pagina di problemi; offset = quanti se ne sono già letti. */
  vulns: (f: { application?: string; offset?: number }) => {
    const p = new URLSearchParams();
    if (f.application) p.set("application", f.application);
    p.set("limit", "50");
    if (f.offset) p.set("offset", String(f.offset));
    return call<{ items: Item[]; total: number }>("GET", `/supplier-portal/vulnerabilities?${p.toString()}`);
  },
  vuln: (id: string) => call<Detail>("GET", `/supplier-portal/vulnerabilities/${q(id)}`),
  act: (ids: string[], action: PortalAction, note = "") =>
    call<BulkResult>("POST", "/supplier-portal/vulnerabilities/actions", { ids, action, note }),
};
