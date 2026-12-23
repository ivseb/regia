// Da dove viene un valore: le voci del gruppo premuto, con il collegamento a ognuna.
import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import type { ChartData, ChartGroup, ChartItem } from "../../api/chartsApi";
import { SEV_NAME } from "../../api/vulnApi";
import { useT } from "../../i18n/react";
import type { ChartSpec } from "../../lib/charts";
import { useStateName } from "../../lib/stateLabels";
import { fmtDate } from "../../i18n/format";
import { groupName, groupTotal, outcomeName, valueText } from "./labels";

export function ChartItems({
  spec,
  data,
  group,
  onClose,
}: {
  spec: ChartSpec;
  data: ChartData;
  group: ChartGroup;
  onClose: () => void;
}) {
  const t = useT();
  const state = useStateName();
  const name = groupName(spec, group, state);
  // La nota è un'altra faccia della voce; fasi, gravità ed esiti hanno un nome per lingua.
  const note = (it: ChartItem) => {
    if (spec.source === "requests") return spec.by === "phase" ? it.note : state(it.note);
    if (spec.source === "releases") return spec.by === "outcome" ? it.note : outcomeName(it.note);
    if (spec.source === "vulnerabilities") return spec.by === "application" ? (SEV_NAME[it.note] ?? it.note) : it.note;
    return it.note;
  };
  // Contando «quante sono», accanto a ognuna si legge la data o da quanto è aperta.
  const value = (it: ChartItem) => {
    if (spec.source === "releases") return fmtDate(it.day);
    if (spec.source === "projects" && spec.measure === "count")
      return it.day ? t("charts.dayEnd", { date: fmtDate(it.day) }) : t("charts.noDay");
    return valueText(spec.measure === "count" ? { measure: "age" } : spec, it.value);
  };
  return (
    <section className="min-w-0 border-t-2 border-rule pt-3" aria-label={name} data-testid="chart-items">
      <div className="flex flex-wrap items-baseline justify-between gap-2 pb-1">
        <h3 className="m-0 text-[16px] font-bold" aria-live="polite">
          {t("charts.itemsOf", { group: name, count: groupTotal(spec, group, data.item_count) })}
        </h3>
        <button
          type="button"
          className="touch-44 border-0 bg-transparent p-0 text-[13px] text-accent underline"
          onClick={onClose}
        >
          {t("charts.itemsClose")}
        </button>
      </div>
      {data.item_count > data.items.length && (
        <p className="m-0 pb-1 text-[13px] text-muted">{t("charts.itemsShown", { shown: data.items.length })}</p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {data.items.map((it) => (
          <li
            key={it.id}
            className="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-4 gap-y-0.5 border-b border-hair py-2 text-[14px] md:grid-cols-[minmax(0,1fr)_minmax(0,13rem)_9rem]"
          >
            <span className="min-w-0 [overflow-wrap:anywhere]">
              <ItemLink spec={spec} it={it}>
                {it.title || it.ref}
              </ItemLink>
              {it.title && it.ref && <span className="ml-2 font-mono text-[12px] text-muted">{it.ref}</span>}
            </span>
            <span className="min-w-0 text-muted [overflow-wrap:anywhere] max-md:order-last max-md:col-span-2">
              {note(it)}
            </span>
            <span className="text-right whitespace-nowrap tabular">{value(it)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

function ItemLink({ spec, it, children }: { spec: ChartSpec; it: ChartItem; children: ReactNode }) {
  if (spec.source === "vulnerabilities")
    return (
      <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: it.ref || undefined }} className="text-accent">
        {children}
      </Link>
    );
  if (spec.source !== "releases")
    return (
      <Link to="/e/$key" params={{ key: it.ref }} className="text-accent">
        {children}
      </Link>
    );
  // Un deploy arrivato da una pipeline senza una scheda del rilascio non ha una pagina sua.
  if (!it.page) return <>{children}</>;
  return (
    <Link to="/releases/$id" params={{ id: it.page }} className="text-accent">
      {children}
    </Link>
  );
}
