// Etichette di una persona dell'organizzazione: tipo, stato e modo di entrare. Le usano l'elenco, la scheda e i gruppi.
import type { AdminMember } from "../../api/adminApi";
import { Tag } from "../../components/adminUi";
import { tr } from "../../i18n/core";

export const TYPE_LABELS: Record<string, string> = {
  get standard() {
    return tr("settings.admin.memberType.standard");
  },
  get requester() {
    return tr("settings.admin.memberType.requester");
  },
  get service() {
    return tr("settings.admin.memberType.service");
  },
  get supplier() {
    return tr("suppliers.memberType");
  },
};
export const STATUS_LABELS: Record<string, string> = {
  get invited() {
    return tr("settings.admin.status.invited");
  },
  get active() {
    return tr("settings.admin.status.active");
  },
  get suspended() {
    return tr("settings.admin.status.suspended");
  },
};

export function accessLabel(m: AdminMember): string {
  if (!m.has_account) return tr("settings.admin.noAccount");
  const parts = [];
  if (m.has_password) parts.push("password");
  if (m.sso) parts.push("SSO");
  return parts.length ? parts.join(tr("settings.admin.and")) : tr("settings.admin.toActivate");
}

export function StatusTag({ status }: { status: string }) {
  const tone = status === "active" ? "ok" : status === "suspended" ? "danger" : "flag";
  return <Tag tone={tone}>{STATUS_LABELS[status] ?? status}</Tag>;
}
