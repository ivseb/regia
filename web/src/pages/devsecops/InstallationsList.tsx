// DevSecOps, «Indirizzi ed esposizione» dentro Ambienti (Environments.tsx): tutte le installazioni dell'organizzazione,
// una riga per servizio e ambiente, con indirizzo ed esposizione da completare sul posto. Aggiunta e
// dismissione restano nella scheda dell'applicazione (Installations.tsx), accanto alle sue versioni.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import {
  ThirdPartyLabel,
  SourceFilter,
  envApi,
  useSource,
  type Installation,
  type InstallationInput,
  environmentName,
} from "../../components/environments";
import { api } from "../../api";
import { tr } from "../../i18n/core";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { reachApi } from "../../api/reachApi";
import { day } from "../vulnerabilities/parts";
import { Addresses, Dettagli, ESPOSIZIONI, exposureText, SaidByPipeline } from "./InstallationFields";
import { useRicarica } from "./Installations";
import { useAddressText } from "../../lib/useAddressText";
import type { EnvironmentsSearch } from "./environmentsSearch";

/** I filtri stanno nell'indirizzo: aprendo un'applicazione e tornando indietro l'elenco è come lo si era lasciato. */
export function InstallationsList({
  search,
  onSearch,
}: {
  search: EnvironmentsSearch;
  onSearch: (s: EnvironmentsSearch) => void;
}) {
  const go = (patch: EnvironmentsSearch) => onSearch({ ...search, ...patch });
  const { q = "", team = "", environment = "", exposure = "", platform = "", retired = false } = search;
  const [typed, setTyped] = useAddressText(q, (text) => go({ q: text.trim() ? text : undefined }), 300);
  const { origine, setSource } = useSource();
  const teams = useQuery({ queryKey: ["teams"], queryFn: api.teams, staleTime: 60_000 });
  const filters = { q: q.trim(), team, environment, exposure, platform, retired, origin: origine || undefined };
  const platforms = useQuery({ queryKey: ["reach", "platforms"], queryFn: reachApi.platforms }).data?.items ?? [];
  const list = useQuery({
    queryKey: ["devsecops", "installazioni-tutte", filters],
    queryFn: () => envApi.allInstallations(filters),
    placeholderData: keepPreviousData,
  });
  const d = list.data;
  const filtered = !!(q.trim() || team || environment || exposure || platform || origine);
  return (
    <div className="flex min-w-0 flex-col gap-6 text-[13.5px]" data-testid="elenco-installazioni">
      <section
        aria-label={tr("governance.vulnerabilities.filtri")}
        className="flex flex-wrap items-end gap-x-4 gap-y-2.5 border-b border-hair pb-4"
      >
        <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
          <span className="label text-muted">{tr("governance.risks.cerca")}</span>
          <input
            className="field py-1.5"
            type="search"
            placeholder={tr("environments.elenco.cerca")}
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
          />
        </label>
        <label className="flex min-w-0 flex-[1_1_150px] flex-col gap-1">
          <span className="label text-muted">{tr("environments.installazioni.ambiente")}</span>
          <Select
            className="field py-1.5"
            value={environment}
            onChange={(e) => go({ environment: e.target.value || undefined })}
          >
            <option value="">{tr("environments.elenco.all_environments")}</option>
            {(d?.envs ?? []).map((e) => (
              <option key={e} value={e}>
                {e}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-[1_1_150px] flex-col gap-1">
          <span className="label text-muted">{tr("environments.installazioni.esposizione")}</span>
          <Select
            className="field py-1.5"
            value={exposure}
            onChange={(e) => go({ exposure: e.target.value || undefined })}
          >
            <option value="">{tr("environments.elenco.all_exposures")}</option>
            {ESPOSIZIONI.map((e) => (
              <option key={e} value={e || "none"}>
                {exposureText(e)}
              </option>
            ))}
          </Select>
        </label>
        {platforms.length > 0 && (
          <label className="flex min-w-0 flex-[1_1_150px] flex-col gap-1">
            <span className="label text-muted">{tr("environments.installazioni.piattaforma")}</span>
            <Select
              className="field py-1.5"
              value={platform}
              onChange={(e) => go({ platform: e.target.value || undefined })}
            >
              <option value="">{tr("environments.elenco.all_exposures")}</option>
              <option value="none">{tr("environments.installazioni.esposizione.ignota")}</option>
              {platforms.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex min-w-0 flex-[1_1_170px] flex-col gap-1">
          <span className="label text-muted">{tr("governance.requirements.team")}</span>
          <Select className="field py-1.5" value={team} onChange={(e) => go({ team: e.target.value || undefined })}>
            <option value="">{tr("governance.vulnerabilities.tutti_i_team")}</option>
            <option value="none">{tr("governance.vulnerabilities.no_team")}</option>
            {(teams.data?.items ?? []).map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
          </Select>
        </label>
        <SourceFilter origine={origine} setSource={setSource} className="flex-[1_1_170px]" />
        <label className="flex min-h-[36px] items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            className="size-4"
            checked={retired}
            onChange={(e) => go({ retired: e.target.checked || undefined })}
          />
          {tr("environments.elenco.also_decommissioned")}
        </label>
      </section>

      <ErrorNote error={list.error} />
      {list.isPending && <Loading className="m-0 text-muted" rows={4} />}
      {d && d.items.length === 0 && (
        <p className="m-0 max-w-2xl text-muted">
          {filtered ? tr("environments.elenco.empty_filters") : tr("environments.elenco.vuoto")}
        </p>
      )}
      {d && d.items.length > 0 && (
        <div className={`flex min-w-0 flex-col gap-2 ${list.isPlaceholderData ? "opacity-60" : ""}`}>
          <p className="m-0 text-[12.5px] text-muted" role="status">
            {d.truncated
              ? tr("environments.elenco.truncated", { n: d.items.length })
              : tr("environments.elenco.count", { count: d.items.length })}
          </p>
          {/* Stretta: ogni riga diventa un blocco, senza scorrere di lato. */}
          <table className="w-full border-collapse text-[13.5px] max-md:block">
            <thead className="max-md:hidden">
              <tr className="label h-9 text-left">
                <th scope="col" className="border-b-2 border-rule pr-3">
                  {tr("environments.elenco.applicazione")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("environments.installazioni.ambiente")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("environments.elenco.versione")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("environments.installazioni.indirizzo")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("environments.installazioni.esposizione")}
                </th>
                {d.can_manage && (
                  <th scope="col" className="border-b-2 border-rule pl-3">
                    <span className="sr-only">{tr("environments.elenco.azioni")}</span>
                  </th>
                )}
              </tr>
            </thead>
            <tbody className="max-md:block">
              {d.items.map((i) => (
                <Riga key={i.id} i={i} canManage={d.can_manage} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

const CELLA = "px-3 py-2 max-md:block max-md:px-0 max-md:py-0.5";

function Riga({ i, canManage }: { i: Installation; canManage: boolean }) {
  const [editing, setEditing] = useState(false);
  const ricarica = useRicarica();
  const save = useMutation({
    mutationFn: (x: InstallationInput) => envApi.updateInstallation(i.id, x),
    onSuccess: () => {
      setEditing(false);
      ricarica();
    },
  });
  const retired = !!i.retired_at;
  const name = i.application || i.service;
  return (
    <>
      <tr
        className={`align-top max-md:block max-md:py-2.5 ${editing ? "" : "border-b border-hair"} ${retired ? "text-muted" : ""}`}
        data-testid={`installazione-${i.service}-${i.environment}`}
      >
        <td className={`${CELLA} pl-0`}>
          <span className="flex flex-wrap items-baseline gap-x-2">
            {i.application_ref ? (
              <Link
                to="/e/$key"
                params={{ key: i.application_ref }}
                search={{ tab: "production" }}
                className="font-semibold"
              >
                {name}
              </Link>
            ) : (
              <span className="font-semibold">{name}</span>
            )}
            <ThirdPartyLabel origin={i.application_origin} />
          </span>
          {!i.application_ref ? (
            <span className="block text-[12px] text-muted">{tr("environments.elenco.no_application")}</span>
          ) : (
            i.service !== name && <span className="block text-[12px] break-all text-muted">{i.service}</span>
          )}
        </td>
        <td className={CELLA}>
          {environmentName(i.environment)}
          {i.ignored && (
            <span
              className="ml-2 border border-hair px-1 text-[11px] whitespace-nowrap text-muted"
              title={tr("environments.installazioni.ignored_title")}
            >
              {tr("environments.installazioni.ignored")}
            </span>
          )}
        </td>
        <td className={CELLA}>
          <span className="font-mono break-all tabular">{i.version}</span>
          <span className="block text-[12px] text-muted tabular max-md:ml-2 max-md:inline">
            {retired
              ? tr("environments.elenco.until_date", { day: day(i.retired_at!) })
              : tr("environments.elenco.dal", { day: day(i.since) })}
          </span>
        </td>
        <td className={CELLA}>
          <Addresses i={i} />
          {i.platform && (
            <span className="block text-[12px] text-muted">
              {tr("environments.installazioni.on_platform", { name: i.platform })}
            </span>
          )}
          <SaidByPipeline i={i} />
        </td>
        <td className={`${CELLA} ${i.exposure === "internet" && !retired ? "font-semibold" : "text-muted"}`}>
          <span className="md:hidden">{tr("environments.installazioni.esposizione")}: </span>
          {exposureText(i.exposure)}
        </td>
        {canManage && (
          <td className="py-1.5 pl-3 text-right max-md:block max-md:pt-2 max-md:pl-0 max-md:text-left">
            {!retired && !editing && (
              <button
                type="button"
                className="btn py-1 text-[12.5px]"
                aria-label={tr("environments.elenco.edit_name", { service: i.service, environment: i.environment })}
                onClick={() => setEditing(true)}
              >
                {tr("environments.installazioni.modifica")}
              </button>
            )}
          </td>
        )}
      </tr>
      {editing && (
        <tr className="border-b border-hair max-md:block">
          <td colSpan={6} className="pt-3 pb-4 max-md:block">
            <Dettagli i={i} pending={save.isPending} onSave={(x) => save.mutate(x)} onClose={() => setEditing(false)} />
            <ErrorNote error={save.error} />
          </td>
        </tr>
      )}
    </>
  );
}
