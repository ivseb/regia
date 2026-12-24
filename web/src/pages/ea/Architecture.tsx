import { Pages } from "../../components/Pages";
import { Quality } from "./Coverage";
import { EntitySelect, Select } from "../../components/select";
import { Fragment, lazy, Suspense, useRef, useState, type FormEvent } from "react";
import { Link, useSearch } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Asset, type ImportReport } from "../../api";
import { PageHeader, useMe } from "../../shell";
import { CatalogId } from "./catalogId";
import { CRITICALITY, Criticality, ErrorNote, SectionTitle, Loading, useSingleSubmission } from "../../components/ui";
import { useCriticalityLabels } from "../../lib/criticality";
import { DataKindsPicker, dataText } from "./ApplicationData";
import { workApi } from "../../api/workApi";
import { AreaTabs } from "./tabs";
import { useTypeNames } from "../../api/typesApi";
import { tr } from "../../i18n/core";
import { useRegulations } from "../../lib/regulations";
import { Trans } from "../../i18n/Trans";
import { crumbs } from "../../lib/crumbs";
import { ThirdPartyLabel } from "../../components/environments";
import { CreateAssistant } from "../ai/CreateAssistant";
import { useDebounced } from "../../lib/useDebounced";

// Catalogo di architettura (piano, passo 2): asset logici con la loro composizione,
// applicazioni con il team owner, team. Le richieste citano gli asset; l'analisi
// tecnica crea gli impatti sulle applicazioni.

type Tab = "asset" | "applications" | "team";

// Metriche di consegna DORA del team (DevSecOps, fase 5a), caricate solo quando si aprono.
const DoraCard = lazy(() => import("../risk/Dora").then((m) => ({ default: m.DoraCard })));

export function Architecture({ tab: fromRoute }: { tab: Tab }) {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = perms.includes("*") || perms.includes("architecture.write");
  // Senza ?tab si parte dalle applicazioni, dove sta «Nuova applicazione» (seconda verifica per
  // compiti): la rotta passa ancora «asset» come scheda predefinita, quindi qui si guarda
  // se la scheda è davvero nell'indirizzo.
  const asked = (useSearch({ strict: false }) as { tab?: Tab }).tab;
  const tab: Tab = asked ? fromRoute : "applications";
  return (
    <>
      <PageHeader path={crumbs("governance", "architecture")} title={tr("governance.architecture.architettura")} />
      <AreaTabs catalog={tab} />
      <div className="flex flex-col gap-8 px-4 md:px-7 py-6">
        {tab === "asset" && <Assets canWrite={canWrite} />}
        {tab === "applications" && (
          <>
            <Quality />
            <Applications canWrite={canWrite} />
          </>
        )}
        {tab === "team" && <Teams />}
      </div>
    </>
  );
}

function Assets({ canWrite }: { canWrite: boolean }) {
  const qc = useQueryClient();
  const assets = useQuery({ queryKey: ["assets"], queryFn: api.assets });
  const [name, setName] = useState("");
  const [kind, setKind] = useState("product");
  const create = useSingleSubmission({
    mutationFn: () => api.createAsset({ name, kind }),
    onSuccess: () => {
      setName("");
      qc.invalidateQueries({ queryKey: ["assets"] });
    },
  });
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{tr("governance.architecture.a_logical_asset_and_that")}</p>
      {canWrite && (
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <label className="flex min-w-0 flex-[1_1_280px] flex-col gap-1">
            <span className="label">{tr("governance.architecture.new_logical_asset")}</span>
            <input
              className="field"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={tr("governance.architecture.ex_private_area")}
            />
          </label>
          <label className="flex w-40 flex-col gap-1">
            <span className="label">{tr("governance.compliance.tipo")}</span>
            <Select className="field" value={kind} onChange={(e) => setKind(e.target.value)}>
              {Object.entries(KINDS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </Select>
          </label>
          <button className="btn btn-primary" disabled={create.isPending}>
            {tr("governance.compliance.add")}
          </button>
        </form>
      )}
      <ErrorNote error={create.error ?? assets.error} />
      {assets.data?.items.length === 0 && (
        <p className="text-muted">{tr("governance.architecture.no_logical_asset_add_one")}</p>
      )}
      {assets.data?.items.map((a) => (
        <AssetBlock key={a.id} asset={a} canWrite={canWrite} />
      ))}
    </>
  );
}

const KINDS: Record<string, string> = {
  get product() {
    return tr("governance.architecture.prodotto");
  },
  get service() {
    return tr("governance.architecture.servizio");
  },
  get channel() {
    return tr("governance.architecture.canale");
  },
  get capability() {
    return tr("governance.architecture.capacita");
  },
  get other() {
    return tr("governance.architecture.altro");
  },
};

function AssetBlock({ asset, canWrite }: { asset: Asset; canWrite: boolean }) {
  const qc = useQueryClient();
  const [adding, setAdding] = useState(false);
  const [appId, setAppId] = useState("");
  const [rel, setRel] = useState("composed_of");
  const done = () => {
    qc.invalidateQueries({ queryKey: ["assets"] });
    qc.invalidateQueries({ queryKey: ["applications"] });
  };
  const add = useSingleSubmission({
    mutationFn: () => api.addComponent(asset.id, appId, rel),
    onSuccess: () => {
      setAppId("");
      done();
    },
  });
  const remove = useMutation({ mutationFn: (app: string) => api.removeComponent(asset.id, app), onSuccess: done });
  // Il tipo si cambia dove si legge: prodotto, servizio, canale...
  const setKind = useMutation({ mutationFn: (kind: string) => api.setAssetKind(asset.id, kind), onSuccess: done });
  const linked = new Set(asset.components.map((c) => c.application_id));
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle
        aside={
          <span className="flex items-center gap-3 text-[12px] text-muted">
            <span className="font-mono">{asset.key}</span>
            {canWrite ? (
              <Select
                aria-label={tr("governance.compliance.tipo")}
                className="field touch-44 !w-auto !py-0.5 text-[12px]"
                value={asset.kind}
                disabled={setKind.isPending}
                onChange={(e) => setKind.mutate(e.target.value)}
              >
                {Object.entries(KINDS).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            ) : (
              <span>{KINDS[asset.kind] ?? asset.kind}</span>
            )}
            {asset.state !== "Attivo" && <span className="text-flag">{asset.state}</span>}
            {canWrite && !adding && (
              <button className="text-accent underline" onClick={() => setAdding(true)}>
                {tr("governance.architecture.link_application")}
              </button>
            )}
          </span>
        }
      >
        {asset.name}
      </SectionTitle>
      {asset.components.length === 0 && (
        <p className="m-0 text-[12.5px] text-muted">{tr("governance.riskdetail.no_application_linked")}</p>
      )}
      {asset.components.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse">
            <tbody>
              {asset.components.map((c) => (
                <tr key={c.application_id} className="border-b border-hair">
                  <td className="w-32 py-1.5 pr-3 font-mono text-[12px] text-accent">
                    <Link to="/e/$key" params={{ key: c.code ?? c.key }} className="no-underline">
                      <CatalogId code={c.code} itemKey={c.key} />
                    </Link>
                  </td>
                  <td className="px-3 py-1.5 font-medium">{c.name}</td>
                  <td className="px-3 py-1.5 text-[12.5px] text-muted">
                    {c.relation === "uses"
                      ? tr("governance.architecture.usa")
                      : tr("governance.architecture.made_up_of")}
                  </td>
                  <td className="px-3 py-1.5">
                    {c.team ?? <span className="text-flag">{tr("governance.vulnerabilities.no_team")}</span>}
                  </td>
                  <td className="px-3 py-1.5">
                    <Criticality value={c.criticality} />
                  </td>
                  <td className="py-1.5 pl-3 text-right">
                    {canWrite && (
                      <button
                        className="text-[12px] text-muted underline hover:text-danger"
                        disabled={remove.isPending}
                        onClick={() => remove.mutate(c.application_id)}
                      >
                        {tr("governance.riskui.unlink")}
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {adding && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            add.mutate();
          }}
        >
          <EntitySelect
            kind="application"
            aria-label={tr("governance.requirements.applicazione")}
            className="field max-w-sm"
            required
            noneLabel={tr("governance.riskdetail.choose_an_application")}
            filter={(o) => !linked.has(o.value)}
            value={appId}
            onChange={setAppId}
          />
          <Select
            aria-label={tr("governance.architecture.relazione")}
            className="field w-40"
            value={rel}
            onChange={(e) => setRel(e.target.value)}
          >
            <option value="composed_of">{tr("governance.architecture.made_up_of")}</option>
            <option value="uses">{tr("governance.architecture.usa")}</option>
          </Select>
          <button className="btn btn-primary" disabled={add.isPending}>
            {tr("governance.riskdetail.collega")}
          </button>
          <button type="button" className="btn" onClick={() => setAdding(false)}>
            {tr("governance.compliance.close")}
          </button>
        </form>
      )}
      <ErrorNote error={add.error ?? remove.error ?? setKind.error} />
    </section>
  );
}

function Applications({ canWrite }: { canWrite: boolean }) {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const needle = useDebounced(search.trim(), 200);
  const apps = useQuery({
    queryKey: ["applications", needle, "catalog", page],
    queryFn: () => api.applications(needle, page * 25, 25),
  });
  const start = canWrite && (
    <div className="flex flex-wrap items-start gap-3">
      <NewApplication />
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

function NewApplication() {
  useCriticalityLabels();
  const norme = useRegulations();
  const tn = useTypeNames();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [f, setF] = useState({
    name: "",
    code: "",
    criticality: "",
    team_id: "",
    critical: false,
    data: "",
    origin: "internal",
  });
  const create = useSingleSubmission({
    mutationFn: () =>
      api.createApplication({
        name: f.name,
        code: f.code || undefined,
        criticality: f.criticality || undefined,
        team_id: f.team_id || undefined,
        supports_critical_function: f.critical,
        data_classification: f.data || undefined,
        origin: f.origin,
      } as never),
    onSuccess: () => {
      setF({ name: "", code: "", criticality: "", team_id: "", critical: false, data: "", origin: "internal" });
      setOpen(false);
      qc.invalidateQueries({ queryKey: ["applications"] });
    },
  });
  if (!open)
    return (
      <button className="btn btn-primary self-start" onClick={() => setOpen(true)}>
        {tn.create("application", tr("governance.requirements.applicazione"))}
      </button>
    );
  return (
    <form
      className="flex flex-wrap items-end gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
        <span className="label">{tr("governance.compliance.nome")}</span>
        <input className="field" required value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
      </label>
      <label className="flex w-32 flex-col gap-1">
        <span className="label">{tr("governance.architecture.codice")}</span>
        <input className="field font-mono" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} />
      </label>
      <label className="flex w-40 flex-col gap-1">
        <span className="label">{tr("governance.architecture.team_owner")}</span>
        <EntitySelect
          kind="team"
          noneLabel="—"
          className="field"
          value={f.team_id}
          onChange={(v) => setF({ ...f, team_id: v })}
        />
      </label>
      <label className="flex w-44 flex-col gap-1">
        <span className="label">{tr("application.origin")}</span>
        <Select className="field" value={f.origin} onChange={(e) => setF({ ...f, origin: e.target.value })}>
          <option value="internal">{tr("application.origin.internal")}</option>
          <option value="third_party">{tr("application.origin.third_party")}</option>
        </Select>
      </label>
      <label className="flex w-32 flex-col gap-1">
        <span className="label">{tr("governance.riskdetail.criticita")}</span>
        <Select className="field" value={f.criticality} onChange={(e) => setF({ ...f, criticality: e.target.value })}>
          <option value="">—</option>
          {Object.entries(CRITICALITY).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </Select>
      </label>
      {/* Tipi di dati come scelta guidata. */}
      <div className="basis-full">
        <DataKindsPicker value={f.data} onChange={(v) => setF({ ...f, data: v })} compact />
      </div>
      <label className="flex items-center gap-2 pb-2">
        <input type="checkbox" checked={f.critical} onChange={(e) => setF({ ...f, critical: e.target.checked })} />
        <span>
          {norme.dora ? tr("governance.architecture.critical_function_dora") : tr("shell.tweaks.criticalFunction")}
        </span>
      </label>
      <button className="btn btn-primary" disabled={create.isPending}>
        {tr("governance.architecture.crea")}
      </button>
      <button type="button" className="btn" onClick={() => setOpen(false)}>
        {tr("governance.compliance.annulla")}
      </button>
      <div className="basis-full">
        <ErrorNote error={create.error} />
      </div>
      {/* Con l'AI accesa: applicazioni simili che potrebbero essere la stessa. */}
      <div className="flex min-w-0 basis-full flex-col">
        <CreateAssistant
          type="application"
          title={f.name}
          description={f.data && dataText({ data_classification: f.data })}
        />
      </div>
    </form>
  );
}

function ImportCSV() {
  const qc = useQueryClient();
  const file = useRef<HTMLInputElement>(null);
  const [csv, setCsv] = useState<string | null>(null);
  const [report, setReport] = useState<ImportReport | null>(null);
  const run = useMutation({
    mutationFn: ({ text, dry }: { text: string; dry: boolean }) => api.importApplications(text, dry),
    onSuccess: (r) => {
      setReport(r);
      if (!r.dry_run) {
        setCsv(null);
        qc.invalidateQueries({ queryKey: ["applications"] });
        qc.invalidateQueries({ queryKey: ["assets"] });
        qc.invalidateQueries({ queryKey: ["teams"] });
      }
    },
  });
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-3">
        <input
          ref={file}
          type="file"
          accept=".csv,text/csv"
          className="hidden"
          onChange={async (e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (!f) return;
            const text = await f.text();
            setCsv(text);
            setReport(null);
            run.mutate({ text, dry: true });
          }}
        />
        <button className="btn" onClick={() => file.current?.click()} disabled={run.isPending}>
          {tr("governance.architecture.import_from_csv")}
        </button>
        <details className="text-[12.5px] text-muted">
          <summary className="cursor-pointer py-2">{tr("ux.csv")}</summary>
          <Trans
            k="governance.architecture.columns_test_asset"
            slots={{
              cols: (
                /* i18n-ok: nomi delle colonne del file */ <code className="font-mono">
                  codice; nome; criticita; funzione_critica; classificazione_dati; team; asset
                </code>
              ),
            }}
          />
        </details>
      </div>
      {report && (
        <div className="flex flex-col gap-2 border-l-2 border-accent pl-4">
          <p className="m-0">
            {report.dry_run ? tr("governance.architecture.prova") : tr("governance.architecture.imported")}
            <Trans
              k="governance.architecture.new_updated"
              slots={{
                created: <span className="font-semibold">{report.created}</span>,
                updated: <span className="font-semibold">{report.updated}</span>,
              }}
            />
            {report.errors > 0 && (
              <>
                ,{" "}
                <span className="font-semibold text-danger">
                  {tr("governance.architecture.rows_with_errors", { count: report.errors })}
                </span>
              </>
            )}
            {report.teams_created.length > 0 &&
              tr("governance.architecture.new_teams", { p: report.teams_created.join(", ") })}
            {report.assets_created.length > 0 &&
              tr("governance.architecture.new_assets", { p: report.assets_created.join(", ") })}
            .
          </p>
          {report.rows
            .filter((r) => r.outcome === "error")
            .map((r) => (
              <p key={r.line} className="m-0 text-[12.5px] text-danger">
                {tr("governance.architecture.riga", { line: r.line })} {r.name && `(${r.name})`}: {r.message}
              </p>
            ))}
          {report.dry_run && csv && (
            <div className="flex gap-2">
              <button
                className="btn btn-primary"
                disabled={run.isPending || report.created + report.updated === 0}
                onClick={() => run.mutate({ text: csv, dry: false })}
              >
                {tr("governance.architecture.confirm_import")}
              </button>
              <button
                className="btn"
                onClick={() => {
                  setCsv(null);
                  setReport(null);
                }}
              >
                {tr("governance.compliance.annulla")}
              </button>
            </div>
          )}
        </div>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}

/** Spazio di delivery del team (work management): la board, oppure il pulsante per crearlo. */
function TeamSpaceCell({ teamId, canWrite }: { teamId: string; canWrite: boolean }) {
  const qc = useQueryClient();
  const spaces = useQuery({ queryKey: ["work", "spaces"], queryFn: workApi.spaces, staleTime: 30_000 });
  const create = useSingleSubmission({
    mutationFn: (key: string) => workApi.createSpace(teamId, key),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["work", "spaces"] }),
  });
  const sp = spaces.data?.items.find((s) => s.team_id === teamId);
  if (sp)
    return (
      <Link
        to="/delivery/board"
        search={{ space: sp.key }}
        className="font-mono text-[12px] text-accent no-underline hover:underline"
      >
        {tr("governance.architecture.board", { key: sp.key })}
      </Link>
    );
  const proposed = spaces.data?.teams_without_space.find((t) => t.id === teamId)?.proposed_key;
  if (!proposed) return null;
  return canWrite ? (
    <span className="flex flex-col gap-0.5">
      <button
        className="btn self-start py-0.5 text-[12.5px]"
        disabled={create.isPending}
        onClick={() => create.mutate(proposed)}
      >
        {tr("governance.architecture.create_the_space", { proposed })}
      </button>
      {create.error && <span className="text-[12px] text-danger">{create.error.message}</span>}
    </span>
  ) : (
    <span className="text-[12px] text-muted">{tr("governance.devsecops.nessuno")}</span>
  );
}

/** Team in Architettura: le applicazioni di ciascuno, la capacità e le metriche di consegna. Si creano e
 *  si gestiscono in un posto solo, Tempo → Team: qui c'è il collegamento. */
function Teams() {
  const teams = useQuery({ queryKey: ["teams"], queryFn: api.teams });
  const [delivery, setDelivery] = useState<string | null>(null); // team con il riquadro delle metriche aperto
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{tr("governance.architecture.team_contact_becomes")}</p>
      <p className="m-0 flex max-w-3xl flex-wrap items-center gap-3">
        <span>{tr("governance.architecture.teams_managed_in_real_time")}</span>
        <Link to="/time/team" className="btn no-underline">
          {tr("governance.architecture.manage_teams")}
        </Link>
      </p>
      <ErrorNote error={teams.error} />
      <div className="overflow-x-auto">
        <table className="w-full max-w-3xl border-collapse">
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="border-b-2 border-rule pr-3">
                {tr("governance.requirements.team")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {tr("governance.riskdetail.referente")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3 text-right">
                {tr("governance.architecture.capacity_days_week")}
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3 text-right">
                {tr("governance.compliance.applicazioni")}
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3">
                {tr("governance.architecture.delivery_space")}
              </th>
            </tr>
          </thead>
          <tbody>
            {teams.data?.items.map((t) => (
              <Fragment key={t.id}>
                <tr className="border-b border-hair">
                  <td className="py-2 pr-3 font-medium">
                    {t.name}
                    <button
                      type="button"
                      aria-expanded={delivery === t.id}
                      className="ml-3 bg-transparent p-0 text-[12px] font-normal text-accent underline"
                      onClick={() => setDelivery(delivery === t.id ? null : t.id)}
                    >
                      {tr("governance.architecture.delivery")}
                    </button>
                  </td>
                  <td className="px-3 py-1.5">
                    {t.lead ?? <span className="text-flag">{tr("governance.devsecops.nessuno")}</span>}
                  </td>
                  <td className="px-3 py-1.5 text-right">
                    <span className="font-mono text-[12px]">{t.capacity_days_week ?? 5}</span>
                  </td>
                  <td className="py-2 pl-3 text-right font-mono text-[12px]">{t.applications}</td>
                  <td className="py-1.5 pl-3">
                    <TeamSpaceCell teamId={t.id} canWrite={false} />
                  </td>
                </tr>
                {delivery === t.id && (
                  <tr className="border-b border-hair">
                    <td colSpan={5} className="py-3">
                      <Suspense fallback={<Loading className="m-0 text-muted" />}>
                        <DoraCard scope="team" subject={t.id} />
                      </Suspense>
                    </td>
                  </tr>
                )}
              </Fragment>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
