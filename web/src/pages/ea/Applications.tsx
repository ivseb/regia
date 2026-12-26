// L'elenco delle applicazioni del catalogo.
import { Pages } from "../../components/Pages";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { CatalogId } from "./catalogId";
import { Criticality, ErrorNote } from "../../components/ui";
import { dataText } from "./ApplicationData";
import { tr } from "../../i18n/core";
import { ThirdPartyLabel } from "../../components/environments";
import { useDebounced } from "../../lib/useDebounced";
import { ImportCSV, NewApplication } from "./NewApplication";

export function Applications({ canWrite, create }: { canWrite: boolean; create?: boolean }) {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const needle = useDebounced(search.trim(), 200);
  const apps = useQuery({
    queryKey: ["applications", needle, "catalog", page],
    queryFn: () => api.applications(needle, page * 25, 25),
  });
  const start = canWrite && (
    <div className="flex flex-wrap items-start gap-3">
      <NewApplication open={create} />
      <ImportCSV />
    </div>
  );
  // Senza applicazioni non c'è niente da cercare né una tabella da leggere: si dice da dove si comincia.
  if (!search && !needle && page === 0 && apps.data?.items.length === 0)
    return (
      <>
        <p className="m-0 max-w-3xl" data-testid="catalog-start">
          {tr("ea.first.why.catalog")} {tr(canWrite ? "ea.first.catalogStart" : "ea.first.ask")}
        </p>
        {start}
      </>
    );
  return (
    <>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-0 flex-[1_1_280px] flex-col gap-1">
          <span className="label">{tr("governance.risks.cerca")}</span>
          <input
            className="field"
            value={search}
            onChange={(e) => {
              setPage(0);
              setSearch(e.target.value);
            }}
            placeholder={tr("governance.architecture.name_code_or_key")}
          />
        </label>
      </div>
      {start}
      <ErrorNote error={apps.error} />
      <Pages page={page} change={setPage} busy={apps.isFetching} more={!!apps.data?.more} />
      <div className="@container/catalogo min-w-0 overflow-x-auto">
        <table className="tab-schede ux-catalog">
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="border-b-2 border-rule pr-3">
                {tr("governance.architecture.codice")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {tr("governance.requirements.applicazione")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {tr("governance.architecture.team_owner")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {tr("governance.riskdetail.criticita")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {tr("governance.architecture.dati")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {tr("governance.devsecops.asset")}
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3">
                {tr("governance.risks.fase")}
              </th>
            </tr>
          </thead>
          <tbody>
            {apps.data?.items.map((a) => (
              <tr key={a.id} className="border-b border-hair hover:bg-sel/50">
                <td data-l={tr("governance.architecture.codice")} className="py-2 pr-3 text-[12px] whitespace-nowrap">
                  <CatalogId code={a.code} itemKey={a.key} />
                </td>
                <td data-l={tr("governance.requirements.applicazione")} className="px-3 py-2">
                  <Link
                    to="/e/$key"
                    params={{ key: a.key }}
                    className="touch-44 inline-flex items-center font-semibold text-accent no-underline hover:underline"
                  >
                    {a.name}
                  </Link>{" "}
                  <ThirdPartyLabel origin={a.origin} />
                </td>
                <td data-l={tr("governance.architecture.team_owner")} className="px-3 py-2">
                  {a.team ?? <span className="text-flag">{tr("governance.vulnerabilities.no_team")}</span>}
                </td>
                <td data-l={tr("governance.riskdetail.criticita")} className="px-3 py-2">
                  <Criticality value={a.criticality} critical={a.supports_critical_function} wrap />
                </td>
                <td data-l={tr("governance.architecture.dati")} className="corta px-3 py-2">
                  {a.data_classification ? dataText(a) : "—"}
                </td>
                <td data-l={tr("governance.devsecops.asset")} className="px-3 py-2 text-[12.5px]">
                  {a.assets.join(", ") || "—"}
                </td>
                <td data-l={tr("governance.risks.fase")} className="py-2 pl-3 text-[12.5px] whitespace-nowrap">
                  {a.joined_into ? (
                    <span className="text-muted">
                      {tr("application.prodotto.convened_short", { title: a.joined_into_title ?? a.joined_into })}
                    </span>
                  ) : (
                    a.state
                  )}
                </td>
              </tr>
            ))}
            {apps.data?.items.length === 0 && (
              <tr>
                <td colSpan={7} className="py-8 text-muted">
                  {tr("governance.architecture.no_application")}
                  {tr("governance.architecture.matches_search")}.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}
