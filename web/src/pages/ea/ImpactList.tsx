// Chi dipende da un elemento, o di che cosa ha bisogno: l'elenco a livelli sotto la mappa, con l'export.
import { useState } from "react";
import type { GraphNode } from "../../api/eaApi";
import { SectionTitle } from "../../components/ui";
import { loc } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { useRegulations } from "../../lib/regulations";

export function ImpactList({
  next,
  title,
  hint,
  levels,
  byID,
  onPick,
  csv,
}: {
  title: string;
  hint: string;
  levels: Map<string, number>;
  next: Map<string, string[]>;
  byID: Map<string, GraphNode>;
  onPick: (id: string) => void;
  csv?: string;
}) {
  const t = useT();
  const norme = useRegulations();
  const [limit, setLimit] = useState(100);
  const rows = [...levels.entries()]
    .filter(([, l]) => l > 0)
    .sort((a, b) => a[1] - b[1] || (byID.get(a[0])?.name ?? "").localeCompare(byID.get(b[0])?.name ?? "", loc()));
  const apps = rows.filter(([id]) => byID.get(id)?.type === "application").length;
  return (
    <section className="flex flex-col gap-1.5">
      <SectionTitle
        aside={
          csv &&
          rows.length > 0 && (
            <a className="text-[12px] text-accent underline" href={csv} download>
              {t("ea.map.downloadCsv")}
            </a>
          )
        }
      >
        {title}
      </SectionTitle>
      <p className="m-0 text-[12px] text-muted">
        {hint}{" "}
        {rows.length === 0 ? t("ea.mapImpact.noneFound") : t("ea.map.itemsSummary", { count: rows.length, apps })}
      </p>
      {rows.length > 0 && (
        <ol className="m-0 flex max-h-72 list-none flex-col overflow-y-auto p-0">
          {rows.slice(0, limit).map(([id, l]) => {
            const n = byID.get(id)!;
            return (
              <li key={id} className="flex items-baseline gap-2 border-b border-hair py-1 text-[12.5px]">
                <span className="w-5 shrink-0 text-right font-mono text-[11px] text-muted" title={t("ea.map.level")}>
                  {l}
                </span>
                <button className="min-w-0 flex-1 break-words text-left hover:text-accent" onClick={() => onPick(id)}>
                  {n.name}
                  {l > 1 && (
                    <span className="block text-[11px] text-muted">
                      {t("ea.mapImpact.via")} {byID.get(next.get(id)?.find((p) => levels.get(p) === l - 1) ?? "")?.name}
                    </span>
                  )}
                </button>
                <span className="shrink-0 text-[11px] text-muted">{n.type_name}</span>
                {n.dora && (
                  <span className="shrink-0 border border-flag px-1 text-[10px] font-semibold text-flag">
                    {norme.criticalLabel()}
                  </span>
                )}
              </li>
            );
          })}
        </ol>
      )}
      {rows.length > limit && (
        <button className="text-accent underline" onClick={() => setLimit((n) => n + 100)}>
          {t("ea.mapImpact.further")} · {limit}/{rows.length}
        </button>
      )}
    </section>
  );
}
