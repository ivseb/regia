// Configurazione → Accesso e sicurezza: come si entra in Regia. Il collegamento con l'accesso aziendale e le regole di
// sicurezza degli accessi sono impostazioni del sistema, non dell'organigramma.
import { Link } from "@tanstack/react-router";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";
import { SecurityTab } from "./Admin";
import { IdentityTab } from "./AdminIdentity";

export type AccessTab = "identity" | "security";
const TABS: { key: AccessTab; label: Key }[] = [
  { key: "identity", label: "organization.access.identity" },
  { key: "security", label: "organization.access.security" },
];

export function AccessSettings({ tab }: { tab: AccessTab }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  return (
    <>
      <PageHeader
        path={t("organization.access.path")}
        title={t("organization.access.title")}
        aiuto={t("organization.access.help")}
      />
      {admin ? (
        <>
          <nav
            aria-label={t("organization.access.title")}
            className="mx-4 flex flex-wrap gap-x-6 border-b border-hair md:mx-7"
          >
            {TABS.map((x) => (
              <Link
                key={x.key}
                to="/settings/access"
                search={{ tab: x.key }}
                aria-current={tab === x.key ? "page" : undefined}
                className="pb-2.5 text-muted no-underline hover:text-fg max-md:pt-3 aria-[current=page]:border-b-2 aria-[current=page]:border-fg aria-[current=page]:font-semibold aria-[current=page]:text-fg"
              >
                {t(x.label)}
              </Link>
            ))}
          </nav>
          {tab === "identity" ? <IdentityTab /> : <SecurityTab />}
        </>
      ) : (
        <p className="px-4 text-muted md:px-7">{t("settings.common.needAdminPermission")}</p>
      )}
    </>
  );
}
