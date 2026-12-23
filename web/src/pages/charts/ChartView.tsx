// Un grafico calcolato: barre, linea nel tempo, numero o tabella. Lo stesso disegno in «Crea grafico» e nei riquadri
// della pagina iniziale, dove i gruppi oltre i primi si contano soltanto.
import type { ChartData, ChartGroup } from "../../api/chartsApi";
import { BarRows } from "../../components/BarRows";
import { TrendLine } from "../../components/TrendLine";
import { useT } from "../../i18n/react";
import { EARLIER, isMonth, isShare, LATER, type ChartSpec } from "../../lib/charts";
import { useStateName } from "../../lib/stateLabels";
import {
  axisText,
  chartTitle,
  countText,
  groupName,
  measureName,
  monthName,
  notesOf,
  shareText,
  valueText,
} from "./labels";

type Props = {
  spec: ChartSpec;
  data: ChartData;
  picked?: string;
  onPick?: (key: string) => void;
  /** Quanti gruppi mostrare al massimo (barre e tabella). */
  max?: number;
};

export function ChartView(props: Props) {
  const t = useT();
  const { spec, data } = props;
  if ((spec.measure === "cost" || spec.measure === "spent") && data.locked?.includes(spec.measure))
    return <p className="m-0 text-muted">{t(`charts.locked.${spec.measure}`)}</p>;
  const notes = notesOf(spec, data);
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {data.count === 0 ? (
        <p className="m-0 text-muted">{t(`charts.nothing.${spec.source}`)}</p>
      ) : (
        <Drawing {...props} />
      )}
      {notes.length > 0 && <p className="m-0 text-[13px] text-muted">{notes.join(" ")}</p>}
    </div>
  );
}

function Drawing({ spec, data, picked, onPick, max }: Props) {
  const t = useT();
  const state = useStateName();
  const name = (g: ChartGroup) => groupName(spec, g, state);
  if (spec.form === "number")
    return (
      <p className="m-0 flex flex-col gap-1">
        <span className="text-[34px] leading-tight font-bold tabular">{valueText(spec, data.total)}</span>
        {spec.measure !== "count" && (
          <span className="text-muted">{shareText(spec, data) ?? countText(spec, data.count)}</span>
        )}
      </p>
    );
  // Se nessuna voce ha un mese non c'è una linea da disegnare: restano le barre.
  if (spec.form === "line" && data.groups.some((g) => isMonth(g.key)))
    return <Line spec={spec} data={data} picked={picked} onPick={onPick} />;
  const groups = max === undefined ? data.groups : data.groups.slice(0, max);
  const hidden = data.groups.length - groups.length;
  const share = isShare(spec.measure);
  // Il budget e la stima sono un limite da non passare: la riga lo segna, il numero oltre il limite si vede.
  const limit = share && spec.measure !== "failed" ? 100 : undefined;
  const detail = (g: ChartGroup) =>
    shareText(spec, g) ?? (spec.measure === "count" ? undefined : countText(spec, g.count));
  return (
    <>
      {spec.form === "table" ? (
        <Table spec={spec} groups={groups} name={name} picked={picked} onPick={onPick} />
      ) : (
        <BarRows
          label={chartTitle(spec)}
          scale={share ? 100 : undefined}
          mark={limit}
          rows={groups.map((g) => ({
            key: g.key,
            label: name(g),
            value: g.value,
            text: valueText(spec, g.value),
            sub: shareText(spec, g),
            over: limit !== undefined && g.value > limit,
            hint: [`${name(g)}: ${valueText(spec, g.value)}`, detail(g)].filter(Boolean).join(" · "),
          }))}
          picked={picked}
          onPick={onPick}
        />
      )}
      {hidden > 0 && <p className="m-0 text-[13px] text-muted">{t("charts.more", { count: hidden })}</p>}
      {data.overlap && <p className="m-0 text-[13px] text-muted">{t("charts.overlap")}</p>}
    </>
  );
}

/** I mesi in linea. Ciò che sta prima, dopo o senza data non è un mese: sta in una nota, non in un punto. */
function Line({ spec, data, picked, onPick }: Props) {
  const t = useT();
  const months = data.groups.filter((g) => isMonth(g.key));
  const outside = (key: string) => {
    const g = data.groups.find((x) => x.key === key);
    return g && valueText(spec, g.value);
  };
  const [earlier, later, undated] = [outside(EARLIER), outside(LATER), outside("")];
  const [first, last] = [months[0].key, months[months.length - 1].key];
  // La griglia è in ore, non in minuti: così le sue righe cadono su numeri tondi.
  const unit = spec.measure === "hours" ? 60 : 1;
  // In un mese senza voci una media o una percentuale non esiste: la linea si interrompe invece di scendere a zero.
  const gaps = isShare(spec.measure) || spec.measure === "age" || spec.measure === "late";
  const notes = [
    earlier && t("charts.earlierNote", { month: monthName(first), value: earlier }),
    later && t("charts.laterNote", { month: monthName(last), value: later }),
    undated && t("charts.undatedNote", { value: undated }),
  ].filter(Boolean);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <TrendLine
        label={chartTitle(spec)}
        points={months.map((g) => ({
          key: g.key,
          label: monthName(g.key),
          short: monthName(g.key, true),
          value: gaps && g.count === 0 ? null : g.value / unit,
        }))}
        format={(v) => valueText(spec, v * unit)}
        axis={(v) => axisText(spec, v * unit)}
        picked={picked}
        onPick={onPick}
      />
      {notes.length > 0 && <p className="m-0 text-[13px] text-muted">{notes.join(" ")}</p>}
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
  const share = isShare(spec.measure);
  const both = spec.measure !== "count";
  return (
    <table className="w-full max-w-2xl border-collapse text-[14px]">
      <thead>
        <tr className="border-b border-rule text-left text-[13px]">
          <th className="py-1.5 pr-4">{t(`charts.by.${spec.by}`)}</th>
          {both && (
            <th className="py-1.5 pr-4 text-right">
              {t(
                share
                  ? `charts.from.${spec.measure as "spent" | "failed" | "estimate"}`
                  : `charts.howMany.${spec.source}`,
              )}
            </th>
          )}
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
            {both && <td className="py-2 pr-4 text-right tabular">{shareText(spec, g) ?? g.count}</td>}
            <td className="py-2 text-right whitespace-nowrap tabular">{valueText(spec, g.value)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
