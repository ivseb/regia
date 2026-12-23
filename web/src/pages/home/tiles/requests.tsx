// I riquadri delle richieste aperte: tutti dai dati dei grafici, quindi solo ciò che chi guarda può aprire.
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { chartQueryOptions } from "../../../api/chartsApi";
import { useT } from "../../../i18n/react";
import { fmtNumber } from "../../../i18n/format";
import type { ChartBy, ChartMeasure, ChartSpec } from "../../../lib/charts";
import { useStateName } from "../../../lib/stateLabels";
import { groupName, valueText } from "../../charts/labels";
import { Figure, Figures, MiniTable, Quiet, TileData } from "./parts";

export const requestChart = (measure: ChartMeasure, by: ChartBy): ChartSpec => ({
  source: "requests",
  measure,
  by,
  form: by === "month" ? "line" : "bars",
});

const OLDEST = 5;

export function RequestsNumbers() {
  const t = useT();
  const state = useStateName();
  const months = useQuery(chartQueryOptions(requestChart("count", "month")));
  const phases = useQuery(chartQueryOptions(requestChart("count", "phase")));
  const waits = useQuery(chartQueryOptions(requestChart("age", "phase")));
  const budget = useQuery(chartQueryOptions(requestChart("budget", "phase")));
  return (
    <TileData q={months}>
      {(m) => {
        const crowded = phases.data?.groups.reduce((a, b) => (b.count > a.count ? b : a), phases.data.groups[0]);
        return (
          <Figures>
            <Figure
              label={t("home.n.requests")}
              value={fmtNumber(m.count)}
              note={t("home.n.arrived", { count: m.groups.at(-1)?.count ?? 0 })}
            />
            {crowded && (
              <Figure
                label={t("home.n.crowded")}
                value={groupName(requestChart("count", "phase"), crowded, state)}
                note={t("charts.count.requests", { count: crowded.count })}
              />
            )}
            {waits.data && waits.data.count > 0 && (
              <Figure
                label={t("home.n.wait")}
                value={valueText({ measure: "age" }, waits.data.total)}
                note={t("home.n.waitNote")}
              />
            )}
            {budget.data && budget.data.count > 0 && (
              <Figure
                label={t("home.n.budget")}
                value={valueText({ measure: "budget" }, budget.data.total)}
                note={t("home.n.budgetNote")}
              />
            )}
          </Figures>
        );
      }}
    </TileData>
  );
}

export function RequestsOldest() {
  const t = useT();
  const state = useStateName();
  // Per mese la nota di ogni voce è la sua fase; le voci arrivano già dalla più vecchia.
  const q = useQuery(chartQueryOptions(requestChart("count", "month")));
  return (
    <TileData q={q}>
      {(d) =>
        d.items.length === 0 ? (
          <Quiet>{t("charts.nothing.requests")}</Quiet>
        ) : (
          <MiniTable
            head={[t("home.col.request"), t("charts.by.phase"), t("home.col.waiting")]}
            rows={d.items.slice(0, OLDEST).map((it) => ({
              key: it.id,
              cells: [
                <Link key="t" to="/e/$key" params={{ key: it.ref }} className="text-accent">
                  {it.title}
                </Link>,
                it.note ? state(it.note) : "–",
                t("charts.days", { count: it.value }),
              ],
            }))}
          />
        )
      }
    </TileData>
  );
}
