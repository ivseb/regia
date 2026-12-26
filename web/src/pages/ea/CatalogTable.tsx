// La tabella delle applicazioni: di ognuna che cosa fa e con che cosa gira, chi ne risponde, quanto conta e con chi parla.
import { Link } from "@tanstack/react-router";
import { ThirdPartyLabel } from "../../components/environments";
import { Criticality } from "../../components/ui";
import { useT } from "../../i18n/react";
import { CatalogId } from "./catalogId";
import type { CatalogRow, RowGroupList } from "./catalogModel";
import { answersText } from "./landscapeTone";

export function CatalogTable({ groups }: { groups: RowGroupList[] }) {
  const t = useT();
  // Chi non legge il grafo non sa con chi parlano: la colonna direbbe a tutti «nessuna».
  const talks = groups.some((g) => g.rows.some((r) => r.talks !== null));
  const columns = [
    t("ea.catalog.application"),
    t("ea.landscape.answers"),
    t("ea.map.criticality"),
    t("ea.landscape.partOf"),
    ...(talks ? [t("ea.landscape.talks")] : []),
  ];
  return (
    <div className="@container/catalogo min-w-0 overflow-x-auto">
      <table className="tab-schede ux-catalog" data-testid="catalog-table">
        <thead>
          <tr className="label h-9 text-left">
            {columns.map((c) => (
              <th key={c} scope="col" className="border-b-2 border-rule pr-4">
                {c}
              </th>
            ))}
          </tr>
        </thead>
        {groups.map((g) => (
          <tbody key={g.name || "all"}>
            {g.name && (
              <tr className="gruppo !m-0 !border-0 !p-0">
                <th
                  scope="rowgroup"
                  colSpan={columns.length}
                  className="block pt-6 pb-1.5 text-left lg:table-cell text-[16px] font-bold"
                >
                  {g.asset?.key ? (
                    <Link to="/e/$key" params={{ key: g.asset.key }} className="text-fg no-underline hover:underline">
                      {g.name}
                    </Link>
                  ) : (
                    g.name
                  )}{" "}
                  <span className="text-[12.5px] font-normal text-muted">
                    {t("ea.catalog.count", { count: g.rows.length })}
                  </span>
                </th>
              </tr>
            )}
            {g.rows.map((r) => (
              <Row key={r.node.id} row={r} labels={columns} talks={talks} />
            ))}
          </tbody>
        ))}
      </table>
    </div>
  );
}

function Row({ row, labels, talks }: { row: CatalogRow; labels: string[]; talks: boolean }) {
  const t = useT();
  const { node, info } = row;
  const who = info ? answersText(node, info) : (node.team ?? "—");
  return (
    <tr className="border-b border-hair align-top hover:bg-sel/50">
      {/* colSpan: sul telefono la prima cella occupa tutta la riga, senza etichetta davanti. */}
      <td colSpan={1} className="py-2.5 pr-4 lg:w-[44%]">
        <span className="flex flex-wrap items-baseline gap-x-2">
          <Link
            to="/e/$key"
            params={{ key: node.key }}
            className="touch-44 inline-flex items-center font-semibold text-accent no-underline hover:underline"
          >
            {node.name}
          </Link>
          <span className="text-[12px]">
            <CatalogId code={node.code} itemKey={node.key} />
          </span>
          <ThirdPartyLabel origin={info?.origin} />
          {info?.joined ? (
            <span className="text-[12.5px] text-muted">
              {row.joinedInto
                ? t("application.prodotto.convened_short", { title: row.joinedInto })
                : t("ea.landscape.joined")}
            </span>
          ) : (
            node.state_category !== "in_progress" && <span className="text-[12.5px] text-muted">{node.state}</span>
          )}
        </span>
        {info?.summary && <p className="m-0 line-clamp-2 text-[13px] text-muted">{info.summary}</p>}
        {!!info?.technologies.length && (
          <p className="m-0 text-[12.5px]">
            {info.technologies.map((x) => `${x.name} ${x.version}`.trim()).join(", ")}
          </p>
        )}
      </td>
      <td data-l={labels[1]} className="py-2.5 pr-4">
        <div>
          <span className={who === t("ea.landscape.owner.missing") ? "text-flag" : ""}>{who}</span>
          {node.team && !who.includes(node.team) && <span className="block text-[12.5px] text-muted">{node.team}</span>}
        </div>
      </td>
      <td data-l={labels[2]} className="py-2.5 pr-4">
        <Criticality value={node.criticality ?? null} critical={node.dora} wrap />
      </td>
      <td data-l={labels[3]} className="py-2.5 pr-4 text-[13px]">
        <div>
          {row.assets.length === 0 && <span className="text-muted">—</span>}
          {row.assets.map((a, i) => (
            <span key={a.id}>
              {i > 0 && ", "}
              {a.key ? (
                <Link to="/e/$key" params={{ key: a.key }} className="text-fg no-underline hover:underline">
                  {a.name}
                </Link>
              ) : (
                a.name
              )}
            </span>
          ))}
        </div>
      </td>
      {talks && (
        <td data-l={labels[4]} className="py-2.5 text-[13px]">
          {row.talks ? (
            <Link
              to="/architecture/map"
              search={{ node: node.key }}
              className="text-accent no-underline hover:underline"
            >
              {t("ea.catalog.talksWith", { count: row.talks })}
            </Link>
          ) : (
            <span className="text-muted">{t("ea.catalog.talksNone")}</span>
          )}
        </td>
      )}
    </tr>
  );
}
