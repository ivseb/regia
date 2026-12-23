// Un grafico calcolato: barre, linea nel tempo, numero o tabella. Lo stesso disegno in «Crea grafico» e nei riquadri
// della pagina iniziale, dove i gruppi oltre i primi si contano soltanto.
import type { ChartData, ChartGroup } from "../../api/chartsApi";
import { BarRows } from "../../components/BarRows";
import { TrendLine } from "../../components/TrendLine";
import { useT } from "../../i18n/react";
import { EARLIER, type ChartSpec } from "../../lib/charts";
import { useStateName } from "../../lib/stateLabels";
import { axisText, chartTitle, countText, groupName, measureName, monthName, valueText } from "./labels";

type Props = {
  spec: ChartSpec;
  data: ChartData;
  picked?: string;
  onPick?: (key: string) => void;
  /** Quanti gruppi mostrare al massimo (barre e tabella). */
  max?: number;
};

export function ChartView({ spec, data, picked, onPick, max }: Props) {
  const t = useT();
  const state = useStateName();
  const name = (g: ChartGroup) => groupName(spec, g, state);
  if (data.count === 0) return <p className="m-0 text-muted">{t(`charts.nothing.${spec.source}`)}</p>;
  if (spec.form === "number")
    return (
      <p className="m-0 flex flex-col gap-1">
        <span className="text-[34px] leading-tight font-bold tabular">{valueText(spec, data.total)}</span>
        {spec.measure !== "count" && <span className="text-muted">{countText(spec, data.count)}</span>}
      </p>
    );
  if (spec.form === "line") return <Line spec={spec} data={data} picked={picked} onPick={onPick} />;
  const groups = max === undefined ? data.groups : data.groups.slice(0, max);
  const hidden = data.groups.length - groups.length;
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {spec.form === "table" ? (
        <Table spec={spec} groups={groups} name={name} picked={picked} onPick={onPick} />
      ) : (
        <BarRows
          label={chartTitle(spec)}
          rows={groups.map((g) => ({
            key: g.key,
            label: name(g),
            value: g.value,
            text: valueText(spec, g.value),
            hint: `${name(g)}: ${valueText(spec, g.value)}${spec.measure === "count" ? "" : ` · ${countText(spec, g.count)}`}`,
          }))}
          picked={picked}
          onPick={onPick}
        />
      )}
      {hidden > 0 && <p className="m-0 text-[13px] text-muted">{t("charts.more", { count: hidden })}</p>}
      {data.overlap && <p className="m-0 text-[13px] text-muted">{t("charts.overlap")}</p>}
    </div>
  );
}

/** I mesi in linea. Ciò che è arrivato prima non è un mese: sta in una nota, non in un punto. */
function Line({ spec, data, picked, onPick }: Props) {
  const t = useT();
  const earlier = data.groups.find((g) => g.key === EARLIER);
  const months = data.groups.filter((g) => g.key !== EARLIER);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <TrendLine
        label={chartTitle(spec)}
        points={months.map((g) => ({
          key: g.key,
          label: monthName(g.key),
          short: monthName(g.key, true),
          // In un mese senza arrivi una media non esiste: la linea si interrompe invece di scendere a zero.
          value: spec.measure === "age" && g.count === 0 ? null : g.value,
        }))}
        format={(v) => valueText(spec, v)}
        axis={(v) => axisText(spec, v)}
        picked={picked}
        onPick={onPick}
      />
      {earlier && months.length > 0 && (
        <p className="m-0 text-[13px] text-muted">
          {t("charts.earlierNote", { month: monthName(months[0].key), value: valueText(spec, earlier.value) })}
        </p>
      )}
    </div>
  );
}

function Table({
  spec,
  groups,
  name,
  picked,
  onPick,
}: {
  spec: ChartSpec;
  groups: ChartGroup[];
  name: (g: ChartGroup) => string;
  picked?: string;
  onPick?: (key: string) => void;
}) {
  const t = useT();
  const both = spec.measure !== "count";
  return (
    <table className="w-full max-w-2xl border-collapse text-[14px]">
      <thead>
        <tr className="border-b border-rule text-left text-[13px]">
          <th className="py-1.5 pr-4">{t(`charts.by.${spec.by}`)}</th>
          {both && <th className="py-1.5 pr-4 text-right">{t("charts.howMany")}</th>}
          <th className="py-1.5 text-right">{measureName(spec)}</th>
        </tr>
      </thead>
      <tbody>
        {groups.map((g) => (
          <tr key={g.key} className={`border-b border-hair ${picked === g.key ? "bg-sel font-semibold" : ""}`}>
            <td className="min-w-0 py-2 pr-4 [overflow-wrap:anywhere]">
              {onPick ? (
                <button
                  type="button"
                  aria-pressed={picked === g.key}
                  className="cursor-pointer border-0 bg-transparent p-0 text-left text-accent underline"
                  onClick={() => onPick(g.key)}
                >
                  {name(g)}
                </button>
              ) : (
                name(g)
              )}
            </td>
            {both && <td className="py-2 pr-4 text-right tabular">{g.count}</td>}
            <td className="py-2 text-right whitespace-nowrap tabular">{valueText(spec, g.value)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
