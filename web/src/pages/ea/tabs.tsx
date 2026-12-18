import { TabRail } from "../../TabRail";
// Schede dell'area Architettura: un'unica barra, con lo stesso ordine in ogni pagina.
// «Catalogo» sono le anagrafiche (Applicazioni, Asset logici, Team); «Analisi» segue l'ordine
// di lavoro: prima si dichiarano dipendenze e capability, poi si guardano mappa e diagrammi.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { PageHeader } from "../../shell";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { crumbs } from "../../crumbs";
import { useMe } from "../../shell";
import { canWriteEA } from "../../eaApi";
import { moduleOn, type ModuleKey } from "../../modules";

export type EaTab = "mappa" | "capability" | "dipendenze" | "razionalizzazione" | "diagrammi" | "continuita";
export type CatalogTab = "applicazioni" | "asset" | "team";

export const CATALOG_TABS: { id: CatalogTab; label: Key }[] = [
  { id: "applicazioni", label: "altro.ea.tabs.applications" },
  { id: "asset", label: "altro.ea.tabs.assets" },
  { id: "team", label: "altro.ea.tabs.teams" },
];

export const EA_TABS: { id: EaTab; label: Key; to: string; module?: ModuleKey }[] = [
  { id: "dipendenze", label: "altro.ea.tabs.dependencies", to: "/architettura/dipendenze" },
  { id: "capability", label: "altro.ea.tabs.capability", to: "/architettura/capability" },
  { id: "mappa", label: "altro.ea.tabs.map", to: "/architettura/mappa" },
  { id: "diagrammi", label: "altro.ea.tabs.diagrams", to: "/architettura/diagrammi" },
  { id: "razionalizzazione", label: "altro.ea.tabs.rationalization", to: "/architettura/razionalizzazione" },
  { id: "continuita", label: "continuita.tab", to: "/architettura/continuita", module: "continuity" },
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
export function AreaTabs({ catalog, active }: { catalog?: CatalogTab; active?: EaTab | "impostazioni" }) {
  const t = useT();
  const me = useMe().data;
  const canConfigure = canWriteEA(me?.active_tenant?.permissions ?? []);
  return (
    <TabRail>
      <div
        role="tablist"
        aria-label={t("altro.ea.tabs.section")}
        className="flex items-start gap-6 overflow-x-auto border-b border-hair px-4 md:px-7"
        data-testid="area-schede"
      >
        <GroupLabel first>{t("altro.eaordine.gruppoCatalogo")}</GroupLabel>
        {CATALOG_TABS.map((c) => (
          <Link
            key={c.id}
            role="tab"
            aria-selected={catalog === c.id}
            to="/architettura"
            search={{ tab: c.id }}
            className={tabClass(catalog === c.id)}
          >
            {t(c.label)}
          </Link>
        ))}
        <GroupLabel>{t("altro.eaordine.gruppoAnalisi")}</GroupLabel>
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
            to="/architettura/impostazioni"
            data-testid="link-impostazioni-architettura"
            title={t("altro.eaordine.impostazioni")}
            className={`ml-auto shrink-0 pb-2.5 text-[12.5px] whitespace-nowrap ${active === "impostazioni" ? "font-semibold text-fg" : "text-muted hover:text-fg"}`}
          >
            {t("altro.eaordine.impostazioniBreve")}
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
  active: EaTab | "impostazioni";
  title?: string;
  actions?: ReactNode;
  children: ReactNode;
  wide?: boolean;
}) {
  const t = useT();
  return (
    <>
      <PageHeader
        path={`${crumbs("governance", "architecture")} / ${active}`}
        title={title ?? t("altro.ea.tabs.title")}
        actions={actions}
      />
      <AreaTabs active={active} />
      <div className={wide ? "flex min-w-0 flex-col" : "flex min-w-0 flex-col gap-8 px-4 py-6 md:px-7"}>{children}</div>
    </>
  );
}
