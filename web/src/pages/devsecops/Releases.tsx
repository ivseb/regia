import { Pages } from "../../components/Pages";
// Elenco dei rilasci (/releases): quelli dichiarati dalla pipeline e quelli pianificati dal release
// manager, con i filtri per change, ambiente e stato, e «Pianifica un rilascio» (verifica per
// compiti, tema «Rilasci»; server: devsecops/plans.go, docs/releases.md). In testa si dice chi crea
// un rilascio e da dove: la pipeline, oppure il release manager da qui.
import { environmentName } from "../../components/environments";
import { useAddressDraft } from "../../lib/useAddressDraft";
import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  grantorNames,
  releasesApi,
  type ReleaseFilter,
  type ReleaseList,
  type ReleaseRow,
  type ReleaseStatus,
} from "../../api/releasesApi";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { EntitySelect, Select } from "../../components/select";
import { SortTh, type SortProps } from "../../components/sorting";
import { useT } from "../../i18n/react";
import { ChangeField } from "./ChangeField";
import type { Key } from "../../i18n/core";
import { crumbs } from "../../lib/crumbs";
import { ReleasesTabs } from "../../components/portfolio-ui";
import { Scelta } from "./parts";
import { PlanButton } from "./PlanButton";
import { ReleaseWindowFields } from "./ReleaseWindowFields";
import { ReleaseWindow, localToIso } from "./ReleaseWindow";
import { FormAsset } from "./AssetRelease";
import { ManualNote } from "./PlannedRelease";
import { NewChangeButton, NewChangeDialog, useCanCreateChange } from "../change/NewChangeDialog";

export type ReleasesSearch = {
  page?: number;
  q?: string;
  change?: string;
  environment?: string;
  status?: ReleaseStatus;
  /** Apre «Pianifica un rilascio», con i valori che seguono già scritti (dal gate di rilascio). */
  plan?: boolean;
  application?: string;
  version?: string;
  /** Con plan: l'asset da rilasciare, o il rilascio di un asset da modificare (devsecops/AssetRelease.tsx). */
  asset?: string;
  edit?: string;
  /** L'elenco di tutti i rilasci; senza, /releases è il pannello (devsecops/ReleasesPanel.tsx). */
  list?: boolean;
  /** Filtro dell'elenco per applicazione (chiave). */
  app?: string;
  /** Con plan: il giorno (AAAA-MM-GG) scelto nel calendario. */
  day?: string;
  /** La colonna per cui l'elenco è in ordine. */
  sort?: string;
};

export const RELEASE_STATUSES: ReleaseStatus[] = ["planned", "published", "released", "production", "cancelled"];

const STATUS_TEXT: Record<ReleaseStatus, Key> = {
  planned: "releases.manage.stato.planned",
  published: "environments.pubblicata.stato",
  released: "releases.manage.stato.released",
  production: "releases.manage.stato.production",
  cancelled: "releases.manage.stato.cancelled",
};
const STATUS_TONE: Record<ReleaseStatus, string> = {
  planned: "text-accent",
  published: "text-muted",
  released: "text-muted",
  production: "font-semibold",
  cancelled: "text-muted line-through",
};

/** «Mario Rossi, Anna Bianchi» oppure «l'amministratore dell'organizzazione». */
function grantorsText(t: ReturnType<typeof useT>, names: string[] | undefined): string {
  return grantorNames(names, t("releases.manage.ruolo.amministratore"));
}

export function ReleasesPage({ search, onSearch }: { search: ReleasesSearch; onSearch: (s: ReleasesSearch) => void }) {
  const t = useT();
  const page = (search.page ?? 1) - 1;
  const f: ReleaseFilter = {
    limit: 25,
    offset: page * 25,
    q: search.q,
    change: search.change ?? "",
    environment: search.environment ?? "",
    status: search.status ?? "",
    application: search.app ?? "",
    sort: search.sort,
  };
  const q = useQuery({
    queryKey: ["releases", f],
    queryFn: () => releasesApi.list(f),
    placeholderData: (prev) => prev,
  });
  const d = q.data;
  const [planning, setPlanning] = useState(!!search.plan);
  const canCreate = useCanCreateChange();
  const [newChange, setNewChange] = useState(false);
  return (
    <>
      <PageHeader
        path={crumbs("delivery")}
        title={t("releases.manage.titolo")}
        actions={
          d &&
          !newChange &&
          !planning && (
            <>
              {canCreate && <NewChangeButton onClick={() => setNewChange(true)} />}
              <PlanButton canPlan={d.can_plan} grantors={d.grantors} onClick={() => setPlanning(true)} />
            </>
          )
        }
      />
      <ReleasesTabs />
      <div className="flex max-w-6xl min-w-0 flex-col gap-7 px-4 pt-5 pb-10 md:px-7">
        <Link
          to="/releases"
          className="touch-44 max-md:inline-flex max-md:items-center self-start text-accent underline"
          data-testid="torna-pannello-rilasci"
        >
          {t("panels.rel.torna")}
        </Link>
        {d?.can_plan && planning && <p className="m-0 text-muted">{t("scale.planNotice")}</p>}
        <details>
          <summary className="touch-44 cursor-pointer text-sm text-accent max-md:py-3">
            {t("releases.manage.chi.titolo")}
          </summary>
          <WhoCreates d={d} />
        </details>
        {canCreate && newChange && <NewChangeDialog onClose={() => setNewChange(false)} />}
        {d?.can_plan && planning && <Plan d={d} search={search} onClose={() => setPlanning(false)} />}
        <section className="flex min-w-0 flex-col gap-3" aria-label={t("releases.manage.elenco")}>
          <SectionTitle
            aside={
              d ? (
                <span className="font-mono text-[12px] text-muted tabular">
                  {t("releases.manage.count", { count: d.total })}
                </span>
              ) : undefined
            }
          >
            {t("releases.manage.elenco")}
          </SectionTitle>
          <Filters d={d} search={search} onSearch={onSearch} />
          <Pages
            page={page}
            busy={q.isFetching}
            more={!!d?.truncated}
            total={d?.total}
            change={(p) => onSearch({ ...search, page: p + 1 })}
          />
          <ErrorNote error={q.error} />
          {q.isPending && <Loading rows={4} />}
          {d && d.items.length === 0 && <p className="m-0 text-muted">{t("releases.manage.vuoto")}</p>}
          {d && d.items.length > 0 && (
            <Table
              rows={d.items}
              sort={search.sort}
              onSort={(sort) => onSearch({ ...search, sort, page: undefined })}
            />
          )}
        </section>
        <Link
          to="/devsecops/gate"
          className="touch-44 max-md:inline-flex max-md:items-center self-start text-accent underline"
          data-testid="vai-decisioni-gate"
        >
          {t("gate.decisioni.goToPanel")}
        </Link>
      </div>
    </>
  );
}

function WhoCreates({ d }: { d?: ReleaseList }) {
  const t = useT();
  return (
    <section
      className="flex max-w-3xl flex-col gap-1.5 border-l-2 border-rule pl-3 text-[13.5px]"
      data-testid="chi-crea-rilasci"
      aria-label={t("releases.manage.chi.titolo")}
    >
      <p className="m-0 font-semibold">{t("releases.manage.chi.titolo")}</p>
      <ul className="m-0 flex list-disc flex-col gap-1 pl-5">
        <li>{t("releases.manage.chi.pipeline")}</li>
        <li>{t("releases.manage.chi.pianificato")}</li>
      </ul>
      {d && !d.can_plan && (
        <p className="m-0 text-muted">{t("releases.manage.chi.no_role", { nomi: grantorsText(t, d.grantors) })}</p>
      )}
    </section>
  );
}

function Filters({
  d,
  search,
  onSearch,
}: {
  d?: ReleaseList;
  search: ReleasesSearch;
  onSearch: (s: ReleasesSearch) => void;
}) {
  const t = useT();
  // «Tutti i rilasci» e «Storico» cambiano i filtri dall'indirizzo.
  const [change, setChange] = useAddressDraft(search.change ?? "");
  const [text, setText] = useAddressDraft(search.q ?? "");
  const set = (patch: Partial<ReleasesSearch>) =>
    onSearch({
      q: text.trim() || undefined,
      change: change.trim() || undefined,
      environment: search.environment,
      status: search.status,
      app: search.app,
      sort: search.sort,
      ...patch,
    });
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      role="search"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        set({});
      }}
    >
      <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
        <span className="label">{t("scale.releaseQ")}</span>
        <input className="field" type="search" maxLength={140} value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
        <span className="label">{t("releases.manage.filtro.change")}</span>
        <input
          className="field"
          value={change}
          onChange={(e) => setChange(e.target.value)}
          onBlur={() => {
            if (change.trim() !== (search.change ?? "")) set({});
          }}
          placeholder={t("releases.manage.filtro.change_example")}
        />
      </label>
      <label className="flex min-w-0 flex-[0_1_200px] flex-col gap-1">
        <span className="label">{t("releases.manage.filtro.ambiente")}</span>
        <Select
          className="field"
          value={search.environment ?? ""}
          onChange={(e) => set({ environment: e.target.value || undefined })}
        >
          <option value="">{t("releases.manage.filtro.tutti")}</option>
          {(d?.environments ?? []).map((e) => (
            <option key={e} value={e}>
              {environmentName(e)}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex min-w-0 flex-[0_1_240px] flex-col gap-1">
        <span className="label">{t("context.filtro.applicazione")}</span>
        <Select
          className="field"
          value={search.app ?? ""}
          onChange={(e) => set({ app: e.target.value || undefined })}
          data-testid="filtro-applicazione"
        >
          <option value="">{t("context.filtro.tutte")}</option>
          {(d?.applications ?? []).map((a) => (
            <option key={a.key} value={a.key}>
              {a.code ? `${a.name} · ${a.code}` : a.name}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex min-w-0 flex-[0_1_220px] flex-col gap-1">
        <span className="label">{t("releases.manage.filtro.stato")}</span>
        <Select
          className="field"
          value={search.status ?? ""}
          onChange={(e) => set({ status: (e.target.value || undefined) as ReleaseStatus | undefined })}
        >
          <option value="">{t("releases.manage.filtro.all_active")}</option>
          {RELEASE_STATUSES.map((s) => (
            <option key={s} value={s}>
              {t(STATUS_TEXT[s])}
            </option>
          ))}
        </Select>
      </label>
      <button className="btn" type="submit">
        {t("scale.submit")}
      </button>
    </form>
  );
}

/** Dove: l'ambiente del rilascio o, per una versione pubblicata, dove gira adesso. */
function whereText(t: ReturnType<typeof useT>, r: ReleaseRow): string {
  if (r.environment) return environmentName(r.environment);
  if (r.kind === "plan") return "—";
  return r.running_in?.length
    ? t("environments.pubblicata.runs_in", { ambienti: r.running_in.map(environmentName).join(", ") })
    : t("environments.pubblicata.not_installed");
}

function Table({ rows, ...sorting }: SortProps & { rows: ReleaseRow[] }) {
  const t = useT();
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[820px] border-collapse text-[13.5px]" data-testid="elenco-rilasci">
        <thead>
          <tr className="label h-9 text-left">
            <th scope="col" className="border-b-2 border-rule pr-3">
              {t("releases.manage.col.versione")}
            </th>
            <SortTh
              {...sorting}
              field="application"
              label={t("releases.manage.col.applicazione")}
              className="border-b-2 border-rule px-3"
            />
            <th scope="col" className="border-b-2 border-rule px-3">
              {t("releases.manage.col.ambiente")}
            </th>
            <SortTh
              {...sorting}
              field="status"
              label={t("releases.manage.col.stato")}
              className="border-b-2 border-rule px-3"
            />
            <SortTh
              {...sorting}
              field="date"
              label={t("releases.manage.col.data")}
              first="desc"
              className="border-b-2 border-rule px-3"
            />
            <th scope="col" className="border-b-2 border-rule px-3">
              {t("releases.manage.col.change")}
            </th>
            <SortTh
              {...sorting}
              field="manual"
              label={t("releases.manage.col.a_mano")}
              first="desc"
              className="border-b-2 border-rule pl-3 text-right"
            />
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.kind + r.id} className="border-b border-hair align-top">
              <td className="py-2 pr-3">
                <Link
                  to="/releases/$id"
                  params={{ id: r.id }}
                  className="touch-44 max-md:inline-flex max-md:items-center font-mono tabular"
                >
                  {r.version}
                </Link>
              </td>
              <td className="px-3 py-2">
                {r.application ? (
                  <>
                    {r.application}
                    {r.application_code && <span className="text-muted"> · {r.application_code}</span>}
                  </>
                ) : (
                  <span className="text-muted">{r.space || "—"}</span>
                )}
                {r.service && r.service !== r.application && (
                  <span className="block text-[12px] text-muted">{r.service}</span>
                )}
              </td>
              <td className={`px-3 py-2 ${r.production ? "font-semibold" : "text-muted"}`}>{whereText(t, r)}</td>
              <td className={`px-3 py-2 ${STATUS_TONE[r.status]}`}>
                {t(STATUS_TEXT[r.status])}
                {r.manual && (
                  <ManualNote
                    m={r.manual}
                    className="block max-w-[260px] text-[12px] font-normal text-flag"
                    testId="riga-a-mano"
                  />
                )}
              </td>
              <td className="px-3 py-2 tabular">
                {r.at ? date(r.at) : r.planned_for ? t("releases.manage.previsto", { data: date(r.planned_for) }) : "—"}
                {r.scheduled_window && (
                  <ReleaseWindow f={r.scheduled_window} className="block text-[12px] text-muted" />
                )}
              </td>
              <td className="px-3 py-2">
                {r.change_number && r.change_number !== r.request_key && (
                  <span className="block font-mono text-[12.5px]">{r.change_number}</span>
                )}
                {r.request_key ? (
                  <Link
                    to="/e/$key"
                    params={{ key: r.request_key }}
                    className="touch-44 max-md:inline-flex max-md:items-center no-underline"
                  >
                    {r.request_title} <span className="font-mono text-[12px] text-muted">· {r.request_key}</span>
                  </Link>
                ) : (
                  !r.change_number && <span className="text-muted">—</span>
                )}
              </td>
              <td className="py-2 pl-3 text-right font-mono tabular">
                {r.manual_items || <span className="text-muted">0</span>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Una sola applicazione, oppure più applicazioni di un asset con un solo change. */
function Plan({ d, search, onClose }: { d: ReleaseList; search: ReleasesSearch; onClose: () => void }) {
  const t = useT();
  const [che, setChe] = useState<"una" | "asset">(search.asset || search.edit ? "asset" : "una");
  return (
    <section
      className="flex max-w-4xl flex-col gap-3 border border-hair p-4"
      aria-label={t("releases.manage.plan")}
      data-testid="pianifica-rilascio"
    >
      <h2 className="m-0 text-[16px] font-bold">{t(search.edit ? "panels.rel.modifica" : "releases.manage.plan")}</h2>
      {!search.edit && (
        <div>
          <Scelta
            label={t("panels.rel.asset.what")}
            value={che}
            onChange={setChe}
            testid="che-cosa-esce"
            options={[
              { key: "una", label: t("panels.rel.asset.una") },
              { key: "asset", label: t("panels.rel.asset.more") },
            ]}
          />
        </div>
      )}
      {che === "asset" ? (
        <FormAsset environments={d.environments} asset={search.asset} id={search.edit} onClose={onClose} />
      ) : (
        <PlanForm d={d} search={search} onClose={onClose} />
      )}
    </section>
  );
}

function PlanForm({ d, search, onClose }: { d: ReleaseList; search: ReleasesSearch; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [version, setVersion] = useState(search.version ?? "");
  const [app, setApp] = useState(search.application ?? "");
  const [space, setSpace] = useState("");
  const [env, setEnv] = useState(search.environment ?? "");
  const [change, setChange] = useState("");
  const [request, setRequest] = useState("");
  const [day, setDay] = useState(search.day ?? "");
  const [winStart, setWinStart] = useState(search.day ? `${search.day}T00:00` : "");
  const [winEnd, setWinEnd] = useState("");
  const plan = useMutation({
    mutationFn: () =>
      releasesApi.plan({
        version: version.trim(),
        application: app || undefined,
        space: space || undefined,
        environment: env || undefined,
        change: change.trim() || undefined,
        request: request || undefined,
        planned_for: day || undefined,
        window_start: localToIso(winStart),
        window_end: localToIso(winEnd),
      }),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ["scope"] });
      void qc.invalidateQueries({ queryKey: ["releases"] });
      void navigate({ to: "/releases/$id", params: { id: res.plan?.id ?? res.release.id } });
    },
  });
  return (
    <>
      <p className="m-0 text-[13px] text-muted">{t("releases.manage.piano.aiuto")}</p>
      <form
        className="grid grid-cols-1 gap-3 sm:grid-cols-2"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          plan.mutate();
        }}
      >
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("releases.manage.piano.versione")}</span>
          <input
            className="field"
            required
            maxLength={200}
            value={version}
            onChange={(e) => setVersion(e.target.value)}
            placeholder={t("releases.manage.piano.version_example")}
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("releases.manage.piano.data")}</span>
          <input className="field" type="date" value={day} onChange={(e) => setDay(e.target.value)} />
        </label>
        <ReleaseWindowFields
          start={winStart}
          end={winEnd}
          onStart={setWinStart}
          onEnd={setWinEnd}
          testId="piano-finestra"
        />
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("releases.manage.piano.applicazione")}</span>
          <EntitySelect
            kind="application"
            value={app}
            onChange={setApp}
            noneLabel={t("releases.manage.piano.nessuna")}
            placeholder={t("releases.manage.piano.search_application")}
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("releases.manage.piano.spazio")}</span>
          <Select className="field" value={space} onChange={(e) => setSpace(e.target.value)}>
            <option value="">{t("releases.manage.piano.nessuno")}</option>
            {d.spaces.map((s) => (
              <option key={s.key} value={s.key}>
                {s.name} · {s.key}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("releases.manage.piano.richiesta")}</span>
          <EntitySelect
            kind="element"
            types={["business_request"]}
            memory="change-richiesta"
            value={request}
            onChange={setRequest}
            noneLabel={t("releases.manage.piano.nessuna")}
            placeholder={t("selectors.change.cerca")}
          />
        </label>
        <ChangeField value={change} onChange={setChange} />
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("releases.manage.piano.ambiente")}</span>
          <Select className="field" value={env} onChange={(e) => setEnv(e.target.value)}>
            <option value="">{t("releases.manage.piano.production_environment")}</option>
            {d.environments.map((e) => (
              <option key={e} value={e}>
                {environmentName(e)}
              </option>
            ))}
          </Select>
        </label>
        <p className="m-0 self-end text-[12px] text-muted sm:col-span-1">{t("releases.manage.piano.hook")}</p>
        <div className="flex flex-wrap gap-2 sm:col-span-2">
          <button
            className="btn btn-primary"
            disabled={plan.isPending || !version.trim() || (!app && !space)}
            data-testid="conferma-pianifica"
          >
            {plan.isPending ? t("releases.manage.piano.in_progress") : t("releases.manage.piano.conferma")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {t("selectors.annulla")}
          </button>
          {!app && !space && (
            <span className="self-center text-[12.5px] text-muted">{t("releases.manage.piano.scope_needed")}</span>
          )}
        </div>
        <div className="sm:col-span-2">
          <ErrorNote error={plan.error} />
        </div>
      </form>
    </>
  );
}
