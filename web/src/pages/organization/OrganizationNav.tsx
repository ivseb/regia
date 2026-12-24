// Navigazione dell'area Organizzazione, uguale in tutte le sue pagine: organigramma, persone e «Chi può fare che
// cosa». Sotto la voce aperta stanno le pagine di secondo livello, come i gruppi e il catalogo dei ruoli. Si mostra solo
// a chi amministra l'organizzazione.
import { Link } from "@tanstack/react-router";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import type { AdminTab } from "../admin/Admin";

export type OrgPage = "chart" | AdminTab;
type Section = "chart" | "people" | "duties";

const PAGES: Record<Exclude<Section, "chart">, { tab: AdminTab; label: Key }[]> = {
  people: [
    { tab: "members", label: "organization.nav.people" },
    { tab: "groups", label: "settings.admin.tab.gruppi" },
  ],
  duties: [
    { tab: "duties", label: "organization.nav.activities" },
    { tab: "roles", label: "settings.admin.tab.ruoli" },
    { tab: "owners", label: "organization.nav.owners" },
  ],
};

const mainClass =
  "shrink-0 pb-2.5 text-muted no-underline hover:text-fg max-md:pt-3 aria-[current=page]:border-b-2 aria-[current=page]:border-fg aria-[current=page]:font-semibold aria-[current=page]:text-fg";
const subClass =
  "rounded-lg px-3 py-1.5 no-underline hover:bg-sel max-md:py-2.5 aria-[current=page]:bg-sel aria-[current=page]:font-semibold";

export function OrganizationNav({ current }: { current: OrgPage }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  if (!perms.includes("*") && !perms.includes("tenant.admin")) return null;
  const section: Section =
    current === "chart" ? "chart" : PAGES.people.some((p) => p.tab === current) ? "people" : "duties";
  const here = (on: boolean) => (on ? "page" : undefined);
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <nav aria-label={t("organization.nav.label")} className="flex flex-wrap gap-x-6 border-b border-hair">
        <Link to="/settings/organization" className={mainClass} aria-current={here(section === "chart")}>
          {t("organization.nav.chart")}
        </Link>
        <Link
          to="/settings/people"
          search={{ tab: "members" }}
          className={mainClass}
          aria-current={here(section === "people")}
        >
          {t("organization.nav.people")}
        </Link>
        <Link
          to="/settings/people"
          search={{ tab: "duties" }}
          className={mainClass}
          aria-current={here(section === "duties")}
        >
          {t("organization.nav.duties")}
        </Link>
      </nav>
      {section !== "chart" && (
        <nav aria-label={t(`organization.nav.${section}`)} className="flex flex-wrap gap-1 text-sm">
          {PAGES[section].map((p) => (
            <Link
              key={p.tab}
              className={subClass}
              to="/settings/people"
              search={{ tab: p.tab }}
              aria-current={here(current === p.tab)}
            >
              {t(p.label)}
            </Link>
          ))}
        </nav>
      )}
    </div>
  );
}
