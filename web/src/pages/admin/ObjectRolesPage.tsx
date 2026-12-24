// Configurazione → Ruoli sui singoli elementi: sponsor, referente, project manager e gli altri incarichi che si danno su
// una richiesta o un progetto, non sull'organizzazione. Qui si verifica anche chi vede un elemento.
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";
import { StakeholderTab } from "./Admin";

export function ObjectRolesPage() {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  return (
    <>
      <PageHeader path={t("organization.objects.path")} title={t("organization.objects.title")} />
      {admin ? (
        <StakeholderTab />
      ) : (
        <p className="px-4 text-muted md:px-7">{t("settings.common.needAdminPermission")}</p>
      )}
    </>
  );
}
