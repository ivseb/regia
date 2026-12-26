// Architettura: si entra dalla mappa; elenco delle applicazioni, asset logici e team sono le sue schede. Chi non legge
// tutta l'organizzazione non ha la mappa: per lui l'ingresso è l'elenco, che mostra ciò che può vedere.
import { PageHeader, useMe } from "../../shell";
import { canReadMap, canWriteEA } from "../../api/eaApi";
import { tr } from "../../i18n/core";
import { crumbs } from "../../lib/crumbs";
import { Applications } from "./Applications";
import { Assets } from "./Assets";
import { Quality } from "./Coverage";
import { MapPage } from "./MapPage";
import { AreaTabs, type CatalogTab } from "./tabs";
import { Teams } from "./Teams";

export function Architecture({ tab: asked, create }: { tab?: CatalogTab; create?: boolean }) {
  const me = useMe().data;
  if (!me) return null;
  const perms = me.active_tenant?.permissions ?? [];
  const canWrite = canWriteEA(perms);
  if (!asked && canReadMap(perms)) return <MapPage />;
  const tab = asked ?? "applications";
  return (
    <>
      <PageHeader path={crumbs("governance", "architecture")} title={tr("governance.architecture.architettura")} />
      <AreaTabs catalog={tab} />
      <div className="flex flex-col gap-8 px-4 md:px-7 py-6">
        {tab === "asset" && <Assets canWrite={canWrite} />}
        {tab === "applications" && (
          <>
            <Applications canWrite={canWrite} create={create} />
            <Quality />
          </>
        )}
        {tab === "team" && <Teams />}
      </div>
    </>
  );
}
