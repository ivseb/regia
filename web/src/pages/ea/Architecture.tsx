import { Quality } from "./Coverage";
import { useSearch } from "@tanstack/react-router";
import { PageHeader, useMe } from "../../shell";
import { AreaTabs } from "./tabs";
import { tr } from "../../i18n/core";
import { crumbs } from "../../lib/crumbs";
import { Applications } from "./Applications";
import { Assets } from "./Assets";
import { Teams } from "./Teams";

// Catalogo di architettura (piano, passo 2): asset logici con la loro composizione,
// applicazioni con il team owner, team. Le richieste citano gli asset; l'analisi
// tecnica crea gli impatti sulle applicazioni.

type Tab = "asset" | "applications" | "team";

export function Architecture({ tab: fromRoute }: { tab: Tab }) {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = perms.includes("*") || perms.includes("architecture.write");
  // Senza ?tab si parte dalle applicazioni, dove sta «Nuova applicazione» (seconda verifica per
  // compiti): la rotta passa ancora «asset» come scheda predefinita, quindi qui si guarda
  // se la scheda è davvero nell'indirizzo.
  const asked = (useSearch({ strict: false }) as { tab?: Tab }).tab;
  const tab: Tab = asked ? fromRoute : "applications";
  return (
    <>
      <PageHeader path={crumbs("governance", "architecture")} title={tr("governance.architecture.architettura")} />
      <AreaTabs catalog={tab} />
      <div className="flex flex-col gap-8 px-4 md:px-7 py-6">
        {tab === "asset" && <Assets canWrite={canWrite} />}
        {tab === "applications" && (
          <>
            <Quality />
            <Applications canWrite={canWrite} />
          </>
        )}
        {tab === "team" && <Teams />}
      </div>
    </>
  );
}
