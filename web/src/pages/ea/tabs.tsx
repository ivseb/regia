import { TabRail } from "../../components/TabRail";
// Schede dell'area Architettura: un'unica barra, con lo stesso ordine in ogni pagina.
// «Catalogo» sono le anagrafiche (Applicazioni, Asset logici, Team); «Analisi» segue l'ordine
// di lavoro: prima si dichiarano dipendenze e capability, poi si guardano mappa e diagrammi.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { PageHeader } from "../../shell";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { crumbs } from "../../lib/crumbs";
import { useMe } from "../../shell";
import { canWriteEA } from "../../api/eaApi";
import { moduleOn, type ModuleKey } from "../../modules";

export type EaTab = "map" | "capability" | "dependencies" | "rationalization" | "diagrams" | "continuity";
export type CatalogTab = "applications" | "asset" | "team";

export const CATALOG_TABS: { id: CatalogTab; label: Key }[] = [
  { id: "applications", label: "ea.tabs.applications" },
  { id: "asset", label: "ea.tabs.assets" },
  { id: "team", label: "ea.tabs.teams" },
];

export const EA_TABS: { id: EaTab; label: Key; to: string; module?: ModuleKey }[] = [
  { id: "dependencies", label: "ea.tabs.dependencies", to: "/architecture/dependencies" },
  { id: "capability", label: "ea.tabs.capability", to: "/architecture/capability" },
  { id: "map", label: "ea.tabs.map", to: "/architecture/map" },
  { id: "diagrams", label: "ea.tabs.diagrams", to: "/architecture/diagrams" },
  { id: "rationalization", label: "ea.tabs.rationalization", to: "/architecture/rationalization" },
  { id: "continuity", label: "continuity.tab", to: "/architecture/continuity", module: "continuity" },
];

const tabClass = (on: boolean) =>
  `shrink-0 pb-2.5 whitespace-nowrap no-underline ${on ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`;

function GroupLabel({ children, first }: { children: ReactNode; first?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`label shrink-0 self-start pt-[3px] whitespace-nowrap ${first ? "" : "border-l border-hair pl-6"}`}
    >
      {children}
    </span>
  );
}

/**
 * La barra delle schede dell'area: gruppo «Catalogo», gruppo «Analisi» e, per chi può configurare,
 * il collegamento alle impostazioni. Lo stesso ordine in tutte le pagine; su schermi stretti scorre
 * soltanto la barra.
 */
export function AreaTabs({
  catalog,
  active,
  external,
}: {
  catalog?: CatalogTab;
  active?: EaTab | "settings";
  external?: boolean;
}) {
  const t = useT();
  const me = useMe().data;
  const canConfigure = canWriteEA(me?.active_tenant?.permissions ?? []);
  return (
    <TabRail>
      <div
        role="tablist"
        aria-label={t("ea.tabs.section")}
        className="flex items-start gap-6 overflow-x-auto border-b border-hair px-4 md:px-7"
        data-testid="area-schede"
      >
        <GroupLabel first>{t("ea.order.catalogGroup")}</GroupLabel>
        {CATALOG_TABS.map((c) => (
          <Link
            key={c.id}
            role="tab"
            aria-selected={catalog === c.id}
            to="/architecture"
            search={{ tab: c.id }}
            className={tabClass(catalog === c.id)}
          >
            {t(c.label)}
          </Link>
        ))}
        <Link role="tab" aria-selected={!!external} to="/external-services" className={tabClass(!!external)}>
          {t("externals.title")}
        </Link>
        <GroupLabel>{t("ea.order.analysisGroup")}</GroupLabel>
        {EA_TABS.filter((tab) => moduleOn(me, tab.module ?? "architecture")).map((tab) => (
          <Link
            key={tab.id}
            role="tab"
            aria-selected={active === tab.id}
            to={tab.to}
            className={tabClass(active === tab.id)}
          >
            {t(tab.label)}
          </Link>
        ))}
        {canConfigure && (
          <Link
            to="/architecture/settings"
            data-testid="link-impostazioni-architettura"
            title={t("ea.order.impostazioni")}
            className={`ml-auto shrink-0 pb-2.5 text-[12.5px] whitespace-nowrap ${active === "settings" ? "font-semibold text-fg" : "text-muted hover:text-fg"}`}
          >
            {t("ea.order.settingsShort")}
          </Link>
        )}
      </div>
    </TabRail>
  );
}

/** Intestazione e schede delle pagine dell'architettura enterprise. */
export function EaPage({
  active,
  title,
  actions,
  children,
  wide,
}: {
  active: EaTab | "settings";
  title?: string;
  actions?: ReactNode;
  children: ReactNode;
  wide?: boolean;
}) {
  const t = useT();
  const here = EA_TABS.find((tab) => tab.id === active)?.label ?? "ea.order.settingsShort";
  return (
    <>
      <PageHeader
        path={`${crumbs("governance", "architecture")} / ${t(here).toLowerCase()}`}
        title={title ?? t("ea.tabs.title")}
        actions={actions}
      />
      <AreaTabs active={active} />
      <div className={wide ? "flex min-w-0 flex-col" : "flex min-w-0 flex-col gap-8 px-4 py-6 md:px-7"}>{children}</div>
    </>
  );
}
