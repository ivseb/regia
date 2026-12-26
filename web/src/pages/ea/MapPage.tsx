// L'ingresso di Architettura: la mappa a riquadri. La rete completa, con capability e fornitori, resta a un clic;
// ci si arriva da soli quando l'elemento chiesto non è un'applicazione né un asset logico.
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { canWriteEA, eaApi, type Graph } from "../../api/eaApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useTypeNames } from "../../api/typesApi";
import { useMe } from "../../shell";
import { Applications } from "./Applications";
import { Landscape } from "./Landscape";
import { NetworkMap } from "./NetworkMap";
import { EaPage } from "./tabs";

function onlyInNetwork(graph: Graph, focus: string | undefined): boolean {
  const f = focus?.toLowerCase();
  const n = f && graph.nodes.find((x) => x.key.toLowerCase() === f || x.id === f || x.code?.toLowerCase() === f);
  return !!n && n.type !== "application" && n.type !== "logical_asset";
}

export function MapPage({ focus, network, stop }: { focus?: string; network?: boolean; stop?: boolean }) {
  const t = useT();
  const canWrite = canWriteEA(useMe().data?.active_tenant?.permissions ?? []);
  const tn = useTypeNames();
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000 });
  const g = graph.data;
  if (g && !g.nodes.some((n) => n.type === "application" || n.type === "logical_asset"))
    return (
      <EaPage active="map">
        <Applications canWrite={canWrite} />
      </EaPage>
    );
  return (
    <EaPage
      active="map"
      wide
      actions={
        canWrite && (
          <Link to="/architecture" search={{ tab: "applications", create: true }} className="btn no-underline">
            {tn.create("application", t("governance.requirements.applicazione"))}
          </Link>
        )
      }
    >
      <ErrorNote error={graph.error} />
      {graph.isPending && <p className="px-4 py-6 text-muted md:px-7">{t("ea.map.loading")}</p>}
      {g &&
        (network || onlyInNetwork(g, focus) ? (
          <>
            <p className="m-0 px-4 pt-3 md:px-7">
              <Link to="/architecture/map">{t("ea.landscape.back")}</Link>
            </p>
            <NetworkMap graph={g} focus={focus} />
          </>
        ) : (
          <Landscape graph={g} focus={focus} stop={stop} />
        ))}
    </EaPage>
  );
}
