// Navigazione dell'area Organizzazione, uguale in tutte le sue pagine: quattro voci (struttura, persone, ruoli,
// identità aziendale) e, sotto, le schede della voce aperta. Si mostra solo a chi amministra l'organizzazione.
import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { TabRail } from "../../TabRail";
import { useLabels } from "../programs/Fields";
import type { AdminTab } from "../Admin";

export type OrgPage = "chart" | "programs" | "reorgs" | AdminTab;
type Section = "structure" | "people" | "roles" | "identity";

const SECTION_OF: Record<OrgPage, Section> = {
  chart: "structure",
  programs: "structure",
  reorgs: "structure",
  members: "people",
  groups: "people",
  roles: "roles",
  duties: "roles",
  objects: "roles",
  owners: "roles",
  identity: "identity",
  security: "identity",
};

const mainClass = (on: boolean) =>
  `shrink-0 pb-2.5 no-underline max-md:pt-3 ${on ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`;
const subClass =
  "rounded-lg px-3 py-1.5 no-underline hover:bg-sel aria-[current=page]:bg-sel aria-[current=page]:font-semibold";

function People({ tab, current, children }: { tab: AdminTab; current: OrgPage; children: ReactNode }) {
  return (
    <Link
      className={subClass}
      to="/settings/people"
      search={{ tab }}
      aria-current={current === tab ? "page" : undefined}
    >
      {children}
    </Link>
  );
}

export function OrganizationNav({ current }: { current: OrgPage }) {
  const t = useT();
  const me = useMe().data;
  const l = useLabels();
  const perms = me?.active_tenant?.permissions ?? [];
  if (!me || !(perms.includes("*") || perms.includes("tenant.admin"))) return null;
  const section = SECTION_OF[current];
  const page = (p: OrgPage) => (current === p ? "page" : undefined);
  return (
    <div className="flex flex-col gap-2">
      <TabRail>
        <nav aria-label={t("organization.nav.label")} className="flex gap-6 overflow-x-auto border-b border-hair">
          <Link
            to="/settings/organization"
            className={mainClass(section === "structure")}
            aria-current={section === "structure" ? "page" : undefined}
          >
            {t("organization.nav.structure")}
          </Link>
          <Link
            to="/settings/people"
            search={{ tab: "members" }}
            className={mainClass(section === "people")}
            aria-current={section === "people" ? "page" : undefined}
          >
            {t("organization.nav.people")}
          </Link>
          <Link
            to="/settings/people"
            search={{ tab: "roles" }}
            className={mainClass(section === "roles")}
            aria-current={section === "roles" ? "page" : undefined}
          >
            {t("organization.nav.roles")}
          </Link>
          <Link
            to="/settings/people"
            search={{ tab: "identity" }}
            className={mainClass(section === "identity")}
            aria-current={section === "identity" ? "page" : undefined}
          >
            {t("organization.nav.identity")}
          </Link>
        </nav>
      </TabRail>
      <nav aria-label={t(`organization.nav.${section}`)} className="flex flex-wrap gap-1 text-sm">
        {section === "structure" && (
          <>
            <Link className={subClass} to="/settings/organization" aria-current={page("chart")}>
              {l("orgChart")}
            </Link>
            <Link className={subClass} to="/settings/programs" aria-current={page("programs")}>
              {l("title")}
            </Link>
            <Link className={subClass} to="/settings/organization/reorgs" aria-current={page("reorgs")}>
              {t("reorg.title")}
            </Link>
            {moduleOn(me, "architecture") && (
              <Link className={subClass} to="/architecture" search={{ tab: "team" }}>
                {l("team")}
              </Link>
            )}
          </>
        )}
        {section === "people" && (
          <>
            <People tab="members" current={current}>
              {t("settings.admin.tab.membri")}
            </People>
            <People tab="groups" current={current}>
              {t("settings.admin.tab.gruppi")}
            </People>
          </>
        )}
        {section === "roles" && (
          <>
            <People tab="roles" current={current}>
              {t("organization.nav.catalog")}
            </People>
            <People tab="duties" current={current}>
              {t("whoDoesWhat.tab")}
            </People>
            <People tab="objects" current={current}>
              {t("settings.admin.tab.objects")}
            </People>
            <People tab="owners" current={current}>
              {t("owners.tab")}
            </People>
          </>
        )}
        {section === "identity" && (
          <>
            <People tab="identity" current={current}>
              {t("organization.nav.idp")}
            </People>
            <People tab="security" current={current}>
              {t("settings.admin.tab.sicurezza")}
            </People>
          </>
        )}
      </nav>
    </div>
  );
}
