// Organizzazioni (tenant) dall'interfaccia, solo per il superamministratore: vedi internal/api/platform/platform.go.
import { call } from "./";

export type OrgRow = {
  id: string;
  slug: string;
  name: string;
  language: "it" | "en";
  base_currency: string;
  members: number;
  created_at: string;
  status: "active" | "suspended" | "offboarding";
};

/** Un'organizzazione eliminata: di lei restano solo queste righe. */
export type DeletedOrg = { slug: string; name: string; members: number; deleted_at: string; deleted_by: string };

export type NewOrg = { name: string; slug: string; language: "it" | "en"; base_currency: string; admin_email?: string };

export type NewOrgResult = {
  tenant_id: string;
  slug: string;
  name: string;
  /** Presente se si è chiesto di invitare un altro amministratore. */
  invite?: { email: string; emailed: boolean; link: { path: string; url?: string; expires_at: string } | null };
  invite_error?: boolean;
};

export const organizationsApi = {
  list: () => call<{ items: OrgRow[]; deleted: DeletedOrg[] }>("GET", "/platform/tenants"),
  create: (body: NewOrg) => call<NewOrgResult>("POST", "/platform/tenants", body),
  rename: (id: string, name: string) =>
    call<{ id: string; name: string }>("PATCH", `/platform/tenants/${id}`, { name }),
  suspend: (id: string) => call<{ id: string; status: string }>("POST", `/platform/tenants/${id}/suspend`),
  reactivate: (id: string) => call<{ id: string; status: string }>("POST", `/platform/tenants/${id}/reactivate`),
  remove: (id: string, confirm: string) => call<void>("POST", `/platform/tenants/${id}/delete`, { confirm }),
};
