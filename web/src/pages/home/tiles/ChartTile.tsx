// Un grafico dentro un riquadro: quelli pronti e quelli fatti dalla persona. Un valore si preme e porta al grafico
// intero, con le voci da cui nasce.
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { chartQueryOptions } from "../../../api/chartsApi";
import { useT } from "../../../i18n/react";
import type { ChartSpec } from "../../../lib/charts";
import { ChartView } from "../../charts/ChartView";
import { Quiet, TileData } from "./parts";

const MAX_GROUPS = 7;

/** `saved`: il grafico salvato da aprire; senza, si apre lo stesso grafico da salvare a parte. */
export function ChartTile({ spec, saved }: { spec: ChartSpec; saved?: string }) {
  const t = useT();
  const q = useQuery(chartQueryOptions(spec));
  return (
    <TileData q={q}>
      {(d) =>
        d.count === 0 ? (
          <Quiet>{t(`charts.nothing.${spec.source}`)}</Quiet>
        ) : (
          <div className="flex min-w-0 flex-col gap-2">
            <ChartView spec={spec} data={d} max={MAX_GROUPS} />
            <Link
              to="/charts/new"
              search={saved ? { v: saved } : spec}
              className="touch-44 inline-flex items-center self-start text-[13px] text-accent print:hidden"
            >
              {t("home.openChart")}
            </Link>
          </div>
        )
      }
    </TileData>
  );
}
