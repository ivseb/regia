import { TabRail } from "../../components/TabRail";
import { Altro } from "../../components/tidy";
// Schede dell'area Architettura: un'unica barra, con lo stesso ordine in ogni pagina.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { PageHeader } from "../../shell";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { crumbs } from "../../lib/crumbs";
import { useMe } from "../../shell";
import { canReadMap, canWriteEA } from "../../api/eaApi";
import { moduleOn, type ModuleKey } from "../../modules";

export type EaTab = "map" | "capability" | "dependencies" | "rationalization" | "diagrams" | "continuity";
export type CatalogTab = "applications" | "asset" | "team";

export const CATALOG_TABS: { id: CatalogTab; label: Key }[] = [
  { id: "applications", label: "ea.tabs.applications" },
  { id: "asset", label: "ea.tabs.assets" },
  { id: "team", label: "ea.tabs.teams" },
];

/** Le pagine che si aprono da «Altro»: servono di rado o a chi le conosce già. */
export const EA_TABS: { id: EaTab; label: Key; to: string; module?: ModuleKey }[] = [
  { id: "map", label: "ea.tabs.map", to: "/architecture/map" },
  { id: "dependencies", label: "ea.tabs.dependencies", to: "/architecture/dependencies" },
  { id: "capability", label: "ea.tabs.capability", to: "/architecture/capability" },
  { id: "diagrams", label: "ea.tabs.diagrams", to: "/architecture/diagrams" },
  { id: "rationalization", label: "ea.tabs.rationalization", to: "/architecture/rationalization" },
  { id: "continuity", label: "continuity.tab", to: "/architecture/continuity", module: "continuity" },
];

type Place = { id: string; label: Key; on: boolean; to: string; search?: { tab: CatalogTab } };

const tabClass = (on: boolean) =>
  `shrink-0 pb-2.5 whitespace-nowrap no-underline ${on ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`;

/**
 * La barra dell'area: mappa, applicazioni, asset logici e servizi esterni. Le altre pagine e le impostazioni stanno in
 * «Altro»; quella aperta compare anche nella barra, così si sa sempre dove si è. Chi non legge tutta l'organizzazione
 * non ha le pagine che nascono dal grafo intero: gli risponderebbero di no.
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
  const perms = me?.active_tenant?.permissions ?? [];
  const everything = canReadMap(perms);
  const page = (id: EaTab): Place => {
    const e = EA_TABS.find((x) => x.id === id)!;
    return { id, label: e.label, to: e.to, on: active === id };
  };
  const inCatalog = (c: (typeof CATALOG_TABS)[number]): Place => ({
    ...c,
    to: "/architecture",
    search: { tab: c.id },
    on: catalog === c.id,
  });
  const [applications, assets, team] = CATALOG_TABS.map(inCatalog);
  const main: Place[] = [
    ...(everything ? [page("map")] : []),
    applications,
    assets,
    { id: "external", label: "externals.title", to: "/external-services", on: !!external },
  ];
  const others: Place[] = [
    ...EA_TABS.filter((x) => x.id !== "map" && moduleOn(me, x.module ?? "architecture"))
      .filter((x) => everything || x.id === "continuity")
      .map((x) => page(x.id)),
    team,
    ...(canWriteEA(perms)
      ? [
          {
            id: "settings",
            label: "ea.order.settingsShort" as const,
            to: "/architecture/settings",
            on: active === "settings",
          },
        ]
      : []),
  ];
  return (
    <div className="flex items-start gap-2 border-b border-hair pr-4 md:pr-7">
      <div className="min-w-0 flex-1">
        <TabRail>
          <div
            role="tablist"
            aria-label={t("ea.tabs.section")}
            className="flex items-start gap-6 overflow-x-auto px-4 md:px-7"
            data-testid="area-schede"
          >
            {[...main, ...others.filter((o) => o.on)].map((p) => (
              <Link
                key={p.id}
                role="tab"
                aria-selected={p.on}
                to={p.to}
                search={p.search ?? {}}
                className={tabClass(p.on)}
              >
                {t(p.label)}
              </Link>
            ))}
          </div>
        </TabRail>
      </div>
      <Altro testId="area-altro" quieto className="-mt-1.5 shrink-0" text={t("ea.landscape.moreViews")}>
        {others.map((p) => (
          <Link key={p.id} to={p.to} search={p.search ?? {}} data-testid={`area-${p.id}`}>
            {t(p.label)}
          </Link>
        ))}
      </Altro>
    </div>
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
