import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { useLabels } from "../programs/Fields";

const tabClass = "rounded-lg px-3 py-2 hover:bg-sel aria-[current=page]:bg-sel aria-[current=page]:font-semibold";

export function OrganizationNav() {
  const t = useT();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const l = useLabels();
  if (!me || !(perms.includes("*") || perms.includes("tenant.admin"))) return null;
  return (
    <nav aria-label={t("programs.orgHome")} className="flex flex-wrap gap-1 border-b border-hair pb-2 text-sm">
      <Link className={tabClass} to="/settings/organization">
        {l("orgChart")}
      </Link>
      <Link className={tabClass} to="/settings/people" search={{ tab: "members" }}>
        {l("people")}
      </Link>
      <Link className={tabClass} to="/settings/people" search={{ tab: "groups" }}>
        {l("groups")}
      </Link>
      {moduleOn(me, "architecture") && (
        <Link className={tabClass} to="/architecture" search={{ tab: "team" }}>
          {l("team")}
        </Link>
      )}
      <Link className={tabClass} to="/settings/programs">
        {l("title")}
      </Link>
      <Link className={tabClass} to="/settings/people" search={{ tab: "roles" }}>
        {l("roles")}
      </Link>
      <Link className={tabClass} to="/settings/people" search={{ tab: "objects" }}>
        {l("verify")}
      </Link>
      <Link className={tabClass} to="/settings/organization/reorgs">
        {t("reorg.title")}
      </Link>
    </nav>
  );
}
