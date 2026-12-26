// L'ingresso della mappa: carica il grafo e lo passa al disegno.
import { useQuery } from "@tanstack/react-query";
import { eaApi } from "../../api/eaApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { NetworkMap } from "./NetworkMap";
import { EaPage } from "./tabs";

export function MapPage({ focus }: { focus?: string }) {
  const t = useT();
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000 });
  return (
    <EaPage active="map" wide>
      <ErrorNote error={graph.error} />
      {graph.isPending && <p className="px-4 py-6 text-muted md:px-7">{t("ea.map.loading")}</p>}
      {graph.data && <NetworkMap graph={graph.data} focus={focus} />}
    </EaPage>
  );
}
