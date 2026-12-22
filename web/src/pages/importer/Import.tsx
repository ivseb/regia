// Configurazione → Import (docs/import.md): procedura guidata per portare in Regia i
// progetti di Jira, YouTrack o di un foglio di calcolo. Passi: origine (file o API),
// analisi, mappatura (salvabile come profilo), anteprima senza salvare, esecuzione in
// background con l'avanzamento, report e annullamento.
import { Select } from "../../components/select";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../../api";
import { adminApi } from "../../api/adminApi";
import {
  DATA_TYPE_LABEL,
  PHASE_LABEL,
  SOURCE_LABEL,
  STATUS_LABEL,
  importApi,
  type Analysis,
  type Catalog,
  type FieldTarget,
  type Mapping,
  type Problem,
  type Report,
  type RowError,
  type Run,
  type Source,
} from "../../api/importApi";
import { PageHeader } from "../../shell";
import { ErrorNote, SectionTitle, date, Loading, useSingleSubmission } from "../../components/ui";
import { ConfirmButton, MutError, Tag, dateTime } from "../../components/adminUi";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { loc, fmtNumber } from "../../i18n/format";
import { tr, type Key } from "../../i18n/core";

const STEPS: Key[] = [
  "import.step.source",
  "import.step.analysis",
  "import.step.mapping",
  "import.step.preview",
  "import.step.run",
  "import.step.report",
];
const WORK_TYPES = [
  { key: "epic", name: "Epic" },
  { key: "story", name: "Story" },
  { key: "task", name: "Task" },
  { key: "bug", name: "Bug" },
];

function dataTypeLabel(t: ReturnType<typeof useT>, dataType: string): string {
  const k = DATA_TYPE_LABEL[dataType];
  return k ? t(k) : dataType;
}

export function ImportPage({ runId, embedded }: { runId?: string; embedded?: boolean }) {
  const t = useT();
  const navigate = useNavigate();
  const open = (run?: string) => navigate({ to: "/settings/import", search: { run } });
  const catalog = useQuery({ queryKey: ["imports", "catalog"], queryFn: importApi.catalog });
  if (catalog.error instanceof ApiError && catalog.error.status === 403) {
    return (
      <>
        {!embedded && <PageHeader path={t("import.path")} title={t("import.title")} />}
        <p className="px-4 text-muted md:px-7">{t("import.noPermission")}</p>
      </>
    );
  }
  return runId ? (
    <RunView key={runId} id={runId} catalog={catalog.data} onBack={() => open()} />
  ) : (
    <ImportHome onOpen={open} catalog={catalog.data} embedded={embedded} />
  );
}

// ---------------------------------------------------------------------
// Pagina iniziale: origine ed elenco delle esecuzioni

function ImportHome({
  onOpen,
  catalog,
  embedded,
}: {
  onOpen: (id: string) => void;
  catalog?: Catalog;
  embedded?: boolean;
}) {
  const t = useT();
  const runs = useQuery({ queryKey: ["imports", "runs"], queryFn: importApi.runs, refetchInterval: 10_000 });
  return (
    <>
      {!embedded && <PageHeader path={t("import.path")} title={t("import.title")} />}
      <div className="flex flex-col gap-6 px-4 pb-10 md:px-7">
        <p className="m-0 max-w-[760px] text-muted">{t("import.intro")}</p>
        <SourceStep onCreated={onOpen} catalog={catalog} />
        <section className="flex flex-col gap-3">
          <SectionTitle>{t("import.recent")}</SectionTitle>
          <ErrorNote error={runs.error} />
          <Table
            head={
              <>
                <Th>{t("import.th.date")}</Th>
                <Th>{t("import.th.source")}</Th>
                <Th hide="hidden md:table-cell">{t("import.th.file")}</Th>
                <Th>{t("import.th.status")}</Th>
                <Th right hide="hidden sm:table-cell">
                  {t("import.th.items")}
                </Th>
                <Th hide="hidden md:table-cell">{t("import.th.space")}</Th>
              </>
            }
            empty={runs.data && runs.data.items.length === 0 ? t("import.none") : undefined}
          >
            {runs.data?.items.map((r) => (
              <tr key={r.id} className="cursor-pointer border-b border-hair hover:bg-sel" onClick={() => onOpen(r.id)}>
                <Td mono className="whitespace-nowrap">
                  <button type="button" className="text-left text-accent underline" onClick={() => onOpen(r.id)}>
                    {date(r.created_at)}
                  </button>
                </Td>
                <Td>{SOURCE_LABEL[r.source] ? t(SOURCE_LABEL[r.source]) : r.source}</Td>
                <Td hide="hidden md:table-cell">
                  <span className="block min-w-0 [overflow-wrap:anywhere]">{r.file_name}</span>
                </Td>
                <Td>
                  <RunStatusTag run={r} />
                </Td>
                <Td right mono hide="hidden sm:table-cell">
                  {r.status === "done" || r.status === "rolled_back" ? r.rows_ok : r.rows_total}
                </Td>
                <Td mono hide="hidden md:table-cell">
                  {r.space_key ?? "—"}
                </Td>
              </tr>
            ))}
          </Table>
        </section>
      </div>
    </>
  );
}

function RunStatusTag({ run }: { run: Run }) {
  const t = useT();
  if (run.interrupted) return <Tag tone="flag">{t("import.interrupted")}</Tag>;
  const tone = {
    done: "ok",
    failed: "danger",
    running: "accent",
    validating: "accent",
    preview: "accent",
    pending: "fg",
    rolled_back: "muted",
  }[run.status] as "ok" | "danger" | "accent" | "fg" | "muted";
  return <Tag tone={tone}>{STATUS_LABEL[run.status] ? t(STATUS_LABEL[run.status]) : run.status}</Tag>;
}

function SourceStep({ onCreated, catalog }: { onCreated: (id: string) => void; catalog?: Catalog }) {
  const t = useT();
  const [source, setSource] = useState<Source>("jira_csv");
  const [file, setFile] = useState<File | null>(null);
  const [delimiter, setDelimiter] = useState("");
  const [pct, setPct] = useState<number | null>(null);
  const [conn, setConn] = useState({
    base_url: "",
    deployment: "cloud" as "cloud" | "server",
    email: "",
    token: "",
    project: "",
    query: "",
  });
  const qc = useQueryClient();
  const isAPI = source.endsWith("_api");
  const upload = useMutation({
    mutationFn: () => importApi.upload(source, file!, delimiter, setPct),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["imports"] });
      onCreated(r.id);
    },
    onSettled: () => setPct(null),
  });
  const connect = useMutation({
    mutationFn: () =>
      importApi.connect({
        source: source as "jira_api" | "youtrack_api",
        base_url: conn.base_url,
        deployment: source === "jira_api" ? conn.deployment : undefined,
        email: source === "jira_api" && conn.deployment === "cloud" ? conn.email : undefined,
        token: conn.token,
        project: conn.project,
        query: conn.query || undefined,
      }),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["imports"] });
      onCreated(r.id);
    },
  });
  const sources =
    catalog?.sources ?? (Object.keys(SOURCE_LABEL) as Source[]).map((k) => ({ key: k, name: t(SOURCE_LABEL[k]) }));
  return (
    <section className="flex flex-col gap-4">
      <SectionTitle>{t("import.new.heading")}</SectionTitle>
      <fieldset className="m-0 flex flex-wrap gap-2 border-0 p-0">
        <legend className="sr-only">{t("import.new.legend")}</legend>
        {sources.map((s) => (
          <label key={s.key} className={`btn cursor-pointer py-1.5 ${source === s.key ? "btn-primary" : ""}`}>
            <input
              type="radio"
              name="source"
              className="sr-only"
              checked={source === s.key}
              onChange={() => setSource(s.key)}
            />
            {s.name}
          </label>
        ))}
      </fieldset>
      {!isAPI ? (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (file) upload.mutate();
          }}
        >
          <p className="m-0 max-w-[720px] text-[13px] text-muted">
            {source === "jira_csv" && t("import.hint.jira_csv")}
            {source === "youtrack_csv" && t("import.hint.youtrack_csv")}
            {source === "csv" && t("import.hint.csv")}
          </p>
          <div className="flex flex-wrap items-end gap-3">
            <Field label={t("import.csvFile")}>
              <input
                className="field w-auto max-w-full"
                type="file"
                accept=".csv,text/csv,text/plain"
                onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              />
            </Field>
            <Field label={t("import.delimiter")}>
              <Select className="field w-auto" value={delimiter} onChange={(e) => setDelimiter(e.target.value)}>
                <option value="">{t("import.delimiter.auto")}</option>
                <option value=",">{t("import.delimiter.comma")}</option>
                <option value=";">{t("import.delimiter.semicolon")}</option>
                <option value={"\t"}>{t("import.delimiter.tab")}</option>
              </Select>
            </Field>
            <button className="btn btn-primary" disabled={!file || upload.isPending}>
              {upload.isPending
                ? pct != null && pct < 1
                  ? t("import.uploading", { pct: Math.round(pct * 100) })
                  : t("import.analyzing")
                : t("import.upload")}
            </button>
          </div>
          <ErrorNote error={upload.error} />
        </form>
      ) : (
        <form
          className="flex flex-col gap-3"
          autoComplete="off"
          onSubmit={(e) => {
            e.preventDefault();
            connect.mutate();
          }}
        >
          <p className="m-0 max-w-[720px] text-[13px] text-muted">{t("import.apiNote")}</p>
          <div className="grid max-w-[760px] grid-cols-1 gap-3 sm:grid-cols-2">
            <Field label={t("import.address")}>
              <input
                className="field"
                type="url"
                required
                placeholder={source === "jira_api" ? t("import.urlJira") : t("import.youtrackUrl")}
                value={conn.base_url}
                onChange={(e) => setConn({ ...conn, base_url: e.target.value })}
              />
            </Field>
            <Field label={t("import.projectKey")}>
              <input
                className="field font-mono"
                required
                value={conn.project}
                onChange={(e) => setConn({ ...conn, project: e.target.value.toUpperCase() })}
              />
            </Field>
            {source === "jira_api" && (
              <Field label={t("import.installation")}>
                <Select
                  className="field"
                  value={conn.deployment}
                  onChange={(e) => setConn({ ...conn, deployment: e.target.value as "cloud" | "server" })}
                >
                  <option value="cloud">{t("import.jiraCloud")}</option>
                  <option value="server">{t("import.jiraServer")}</option>
                </Select>
              </Field>
            )}
            {source === "jira_api" && conn.deployment === "cloud" && (
              <Field label={t("import.emailToken")}>
                <input
                  className="field"
                  type="email"
                  required
                  value={conn.email}
                  onChange={(e) => setConn({ ...conn, email: e.target.value })}
                />
              </Field>
            )}
            <Field label={source === "jira_api" ? t("import.tokenApi") : t("import.tokenPermanent")}>
              <input
                className="field font-mono"
                type="password"
                required
                autoComplete="off"
                value={conn.token}
                onChange={(e) => setConn({ ...conn, token: e.target.value })}
              />
            </Field>
            <Field label={source === "jira_api" ? t("import.jql") : t("import.queryExtra")}>
              <input
                className="field font-mono"
                value={conn.query}
                onChange={(e) => setConn({ ...conn, query: e.target.value })}
              />
            </Field>
          </div>
          <div>
            <button className="btn btn-primary" disabled={connect.isPending}>
              {connect.isPending ? t("import.verifying") : t("import.connect")}
            </button>
          </div>
          <ErrorNote error={connect.error} />
        </form>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Un'esecuzione: analisi, mappatura, anteprima, avanzamento, report

function stepOf(r: Run): number {
  if (r.status === "validating") return 0;
  if (r.status === "pending") return 2;
  if (r.status === "preview") return 3;
  if (r.status === "running" && !r.interrupted) return r.progress.phase === "rolling_back" ? 5 : 4;
  if (r.status === "running") return 4;
  if (r.status === "failed") return r.started_at ? 4 : 2;
  return 5;
}

function RunView({ id, catalog, onBack }: { id: string; catalog?: Catalog; onBack: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const run = useQuery({
    queryKey: ["imports", "run", id],
    queryFn: () => importApi.run(id),
    refetchInterval: (q) =>
      q.state.data && (q.state.data.status === "running" || q.state.data.status === "validating") ? 1000 : false,
  });
  const r = run.data;
  const [editing, setEditing] = useState(false);
  const refresh = () => qc.invalidateQueries({ queryKey: ["imports"] });
  if (!r) {
    return (
      <>
        <PageHeader path={t("import.path")} title={t("import.importTitle")} />
        <div className="px-4 md:px-7">
          <ErrorNote error={run.error} />
          {run.isPending && <Loading className="text-muted" />}
        </div>
      </>
    );
  }
  const step = stepOf(r);
  const canMap =
    (r.status === "pending" || r.status === "preview" || (r.status === "failed" && !r.started_at)) &&
    !!r.analysis &&
    !!r.mapping;
  const showMapping = canMap && (r.status !== "preview" || editing);
  return (
    <>
      <PageHeader
        path={t("import.path")}
        title={r.file_name}
        actions={
          <button type="button" className="btn" onClick={onBack}>
            {t("import.all")}
          </button>
        }
      />
      <div className="flex flex-col gap-6 px-4 pb-12 md:px-7">
        <Stepper step={step} />
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[13px] text-muted">
          <span>{t(SOURCE_LABEL[r.source])}</span>
          <RunStatusTag run={r} />
          <span>{t("import.createdAt", { when: dateTime(r.created_at) })}</span>
          {r.created_by && <span>{t("import.createdBy", { name: r.created_by })}</span>}
          {r.profile && <span>{t("import.profileTag", { name: r.profile })}</span>}
        </div>
        {r.status === "validating" && <ProgressBar p={r.progress} label={t("import.readingApi")} indeterminate />}
        {r.status === "failed" && <FailedNote run={r} onDone={refresh} />}
        {r.analysis && <AnalysisSummary a={r.analysis} />}
        {showMapping && catalog && (
          <MappingEditor
            key={r.id + (r.mapping ? JSON.stringify(r.mapping).length : 0)}
            run={r}
            catalog={catalog}
            onSaved={() => {
              setEditing(false);
              refresh();
            }}
          />
        )}
        {r.status === "preview" && r.report && (
          <PreviewSection run={r} editing={editing} onEdit={() => setEditing((v) => !v)} onStarted={refresh} />
        )}
        {r.status === "running" && <RunningSection run={r} onResumed={refresh} />}
        {(r.status === "done" || r.status === "rolled_back" || (r.status === "failed" && r.report)) && r.report && (
          <ReportSection run={r} onDone={refresh} />
        )}
      </div>
    </>
  );
}

function Stepper({ step }: { step: number }) {
  const t = useT();
  return (
    <ol className="m-0 flex list-none flex-wrap gap-x-1 gap-y-2 p-0" aria-label={t("import.stepsLabel")}>
      {STEPS.map((s, i) => (
        <li key={s} className="flex items-center gap-1" aria-current={i === step ? "step" : undefined}>
          <span
            className={`inline-flex items-center gap-1.5 border px-2 py-0.5 text-[12px] ${
              i === step
                ? "border-accent bg-accent font-semibold text-accent-fg"
                : i < step
                  ? "border-rule text-fg"
                  : "border-hair text-muted"
            }`}
          >
            <span className="font-mono tabular">{i + 1}</span>
            {t(s)}
          </span>
          {i < STEPS.length - 1 && (
            <span className="text-muted" aria-hidden="true">
              ›
            </span>
          )}
        </li>
      ))}
    </ol>
  );
}

function ProgressBar({ p, label, indeterminate }: { p: Run["progress"]; label?: string; indeterminate?: boolean }) {
  const t = useT();
  const pct = p.total > 0 ? Math.min(100, Math.round((p.done / p.total) * 100)) : 0;
  return (
    <div className="flex max-w-[640px] flex-col gap-1.5" role="status" aria-live="polite">
      <div className="flex justify-between text-[13px]">
        <span className="font-semibold">
          {label ?? (PHASE_LABEL[p.phase ?? ""] ? t(PHASE_LABEL[p.phase ?? ""]) : p.phase)}
        </span>
        <span className="font-mono tabular text-muted">
          {p.total > 0
            ? t("import.ofTotal", { done: fmtNumber(p.done), total: fmtNumber(p.total) })
            : indeterminate
              ? t("import.readCount", { done: fmtNumber(p.done) })
              : ""}
        </span>
      </div>
      <div className="h-2 w-full bg-hair" aria-hidden="true">
        <div className="h-2 bg-accent" style={{ width: `${indeterminate && p.total === 0 ? 30 : pct}%` }} />
      </div>
      {p.message && <span className="text-[13px] text-danger">{p.message}</span>}
    </div>
  );
}

function FailedNote({ run, onDone }: { run: Run; onDone: () => void }) {
  const t = useT();
  return (
    <div role="alert" className="flex flex-col gap-2 border-l-2 border-danger px-4 py-2">
      <span className="font-semibold text-danger">{t("import.failed")}</span>
      <span>{run.progress.message ?? t("import.failedDefault")}</span>
      {run.started_at && (
        <>
          <span className="text-[13px] text-muted">{t("import.failedKeep")}</span>
          <ResumeControls run={run} onDone={onDone} />
        </>
      )}
    </div>
  );
}

function ResumeControls({ run, onDone }: { run: Run; onDone: () => void }) {
  const t = useT();
  const [token, setToken] = useState("");
  const start = useSingleSubmission({
    mutationFn: () => importApi.start(run.id, token ? { token } : undefined),
    onSuccess: onDone,
  });
  const rollback = useMutation({ mutationFn: () => importApi.rollback(run.id), onSuccess: onDone });
  return (
    <div className="flex flex-wrap items-end gap-2">
      {run.needs_token && (
        <Field label={t("import.tokenAgain")}>
          <input
            className="field font-mono"
            type="password"
            autoComplete="off"
            value={token}
            onChange={(e) => setToken(e.target.value)}
          />
        </Field>
      )}
      <button
        type="button"
        className="btn btn-primary py-1.5"
        disabled={start.isPending}
        onClick={() => start.mutate()}
      >
        {t("import.resume")}
      </button>
      <ConfirmButton
        label={t("import.cancelImport")}
        confirm={t("import.cancelConfirm")}
        danger
        pending={rollback.isPending}
        onConfirm={() => rollback.mutate()}
      />
      <MutError errors={[start.error, rollback.error]} />
    </div>
  );
}

// ---------------------------------------------------------------------
// Analisi

function AnalysisSummary({ a }: { a: Analysis }) {
  const t = useT();
  const stats: [string, number][] = [
    [t("import.stat.items"), a.issues],
    [t("import.stat.types"), a.types.length],
    [t("import.stat.states"), a.states.length],
    [t("import.stat.people"), a.users.length],
    [t("import.stat.fields"), a.fields.length],
    [t("import.stat.sprints"), a.sprints.length],
    [t("import.stat.comments"), a.comments],
    [t("import.stat.worklogs"), a.worklogs],
    [t("import.stat.links"), a.links],
    [t("import.stat.attachments"), a.attachments],
  ];
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle aside={<span className="text-[12px] text-muted">{a.projects.map((p) => p.name).join(", ")}</span>}>
        {t("import.analysis")}
      </SectionTitle>
      <Stats items={stats} />
      {a.warnings.length > 0 && (
        <ul className="m-0 flex flex-col gap-1 pl-5 text-[13px] text-flag">
          {a.warnings.map((w) => (
            <li key={w}>{w}</li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Stats({ items, danger }: { items: [string, number | string][]; danger?: string[] }) {
  return (
    <dl className="m-0 grid grid-cols-2 gap-x-6 gap-y-2 sm:flex sm:flex-wrap sm:gap-x-8">
      {items.map(([k, v]) => (
        <div key={k} className="flex flex-col">
          <dt className="label text-muted">{k}</dt>
          <dd
            className={`m-0 font-mono text-[17px] font-semibold tabular ${danger?.includes(k) && Number(v) > 0 ? "text-danger" : ""}`}
          >
            {typeof v === "number" ? fmtNumber(v) : v}
          </dd>
        </div>
      ))}
    </dl>
  );
}

// ---------------------------------------------------------------------
// Mappatura

function MappingEditor({ run, catalog, onSaved }: { run: Run; catalog: Catalog; onSaved: () => void }) {
  const t = useT();
  const a = run.analysis!;
  const [m, setM] = useState<Mapping>(() => structuredClone(run.mapping!));
  const [problems, setProblems] = useState<Problem[]>([]);
  const [profileName, setProfileName] = useState("");
  const [profileID, setProfileID] = useState("");
  const qc = useQueryClient();
  const set = (patch: Partial<Mapping>) => setM((cur) => ({ ...cur, ...patch }));
  const save = useMutation({
    mutationFn: () => importApi.saveMapping(run.id, m),
    onSuccess: (res) => {
      setProblems(res.problems);
      qc.setQueryData(["imports", "run", run.id], res.run);
    },
  });
  const preview = useMutation({
    mutationFn: async () => {
      const res = await importApi.saveMapping(run.id, m);
      setProblems(res.problems);
      if (res.problems.length > 0) throw new ApiError(422, "mapping", tr("import.fixProblems"));
      return importApi.preview(run.id);
    },
    onSuccess: (r) => {
      qc.setQueryData(["imports", "run", run.id], r);
      onSaved();
    },
  });
  const apply = useMutation({
    mutationFn: () => importApi.applyProfile(run.id, profileID),
    onSuccess: (res) => {
      setProblems(res.problems);
      if (res.run.mapping) setM(structuredClone(res.run.mapping));
      qc.setQueryData(["imports", "run", run.id], res.run);
    },
  });
  const saveProfile = useMutation({
    mutationFn: async () => {
      await importApi.saveMapping(run.id, m);
      return importApi.saveProfile({ name: profileName, run_id: run.id });
    },
    onSuccess: () => {
      setProfileName("");
      qc.invalidateQueries({ queryKey: ["imports", "catalog"] });
    },
  });
  const usedTypes = useMemo(() => WORK_TYPES.filter((w) => Object.values(m.types).includes(w.key)), [m.types]);
  const problemsOf = (section: string) =>
    problems.filter((p) => p.section === section || p.section.startsWith(section + "."));
  return (
    <section className="flex flex-col gap-6" aria-label={t("import.mapping")}>
      <SectionTitle aside={<span className="text-[12px] text-muted">{t("import.mappingAside")}</span>}>
        {t("import.mappingTitle")}
      </SectionTitle>
      <p className="m-0 max-w-[760px] border-l-2 border-flag px-3 text-[13px]">{t("import.noHistory")}</p>

      {catalog.profiles.length > 0 && (
        <div className="flex flex-wrap items-end gap-2">
          <Field label={t("import.profile")}>
            <Select className="field w-auto min-w-52" value={profileID} onChange={(e) => setProfileID(e.target.value)}>
              <option value="">{t("import.chooseProfile")}</option>
              {catalog.profiles.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          </Field>
          <button
            type="button"
            className="btn py-1.5"
            disabled={!profileID || apply.isPending}
            onClick={() => apply.mutate()}
          >
            {t("import.apply")}
          </button>
          <MutError errors={[apply.error]} />
        </div>
      )}

      <Block title={t("import.destination")} problems={problemsOf("space")}>
        <fieldset className="m-0 flex flex-wrap gap-4 border-0 p-0">
          <legend className="sr-only">{t("import.destinationLegend")}</legend>
          <label className="flex items-center gap-2">
            <input
              type="radio"
              checked={m.space.mode === "existing"}
              onChange={() => set({ space: { mode: "existing", key: catalog.spaces[0]?.key ?? "" } })}
            />
            {t("import.existingSpace")}
          </label>
          <label className="flex items-center gap-2">
            <input
              type="radio"
              checked={m.space.mode === "new"}
              onChange={() =>
                set({
                  space: {
                    mode: "new",
                    key: a.key_prefix ?? "",
                    team_name: a.key_prefix ?? "",
                    keep_numbers: !!a.key_prefix,
                  },
                })
              }
            />
            {t("import.newSpace")}
          </label>
        </fieldset>
        {m.space.mode === "existing" ? (
          <Field label={t("import.space")}>
            <Select
              className="field w-auto min-w-60"
              value={m.space.key}
              onChange={(e) => set({ space: { mode: "existing", key: e.target.value } })}
            >
              <option value="">{t("import.choose")}</option>
              {catalog.spaces.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.key} · {s.name}
                </option>
              ))}
            </Select>
          </Field>
        ) : (
          <div className="flex flex-wrap items-end gap-3">
            <Field label={t("import.teamName")}>
              <input
                className="field w-60 max-w-full"
                value={m.space.team_name ?? ""}
                onChange={(e) => set({ space: { ...m.space, team_name: e.target.value } })}
              />
            </Field>
            <Field label={t("import.spaceKey")}>
              <input
                className="field w-32 font-mono"
                value={m.space.key}
                onChange={(e) =>
                  set({ space: { ...m.space, key: e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, "") } })
                }
              />
            </Field>
            {a.key_prefix && (
              <label className="flex items-center gap-2 pb-2">
                <input
                  type="checkbox"
                  checked={!!m.space.keep_numbers}
                  onChange={(e) => set({ space: { ...m.space, keep_numbers: e.target.checked } })}
                />
                {t("import.keepNumbers", { prefix: a.key_prefix, key: m.space.key || a.key_prefix })}
              </label>
            )}
          </div>
        )}
        <div className="flex flex-wrap items-end gap-3">
          <Field label={t("import.dateFormat")}>
            <Select
              className="field w-auto"
              value={m.date_format}
              onChange={(e) => set({ date_format: e.target.value })}
            >
              <option value="auto">{t("import.auto")}</option>
              {catalog.date_formats.map((f) => (
                <option key={f.key} value={f.key}>
                  {f.name} · {f.example}
                </option>
              ))}
            </Select>
          </Field>
          <span className="pb-2 text-[12.5px] text-muted">
            {t("import.recognized", {
              format: catalog.date_formats.find((f) => f.key === a.date_format)?.name ?? a.date_format,
              tz: m.timezone ?? "Europe/Rome",
            })}
          </span>
        </div>
      </Block>

      {a.header && m.columns && (
        <ColumnsBlock
          header={a.header}
          columns={m.columns}
          roles={catalog.roles}
          open={run.source === "csv"}
          problems={problemsOf("columns")}
          onChange={(columns) => set({ columns })}
        />
      )}

      <Block title={t("import.types")} problems={problemsOf("types")}>
        <MapTable head={[t("import.typeSource"), t("import.typeTarget")]}>
          {a.types.map((ty) => (
            <MapRow key={ty.name} label={ty.name} count={ty.count}>
              <Select
                className="field"
                value={m.types[ty.name] ?? ""}
                onChange={(e) => set({ types: { ...m.types, [ty.name]: e.target.value } })}
              >
                {WORK_TYPES.map((w) => (
                  <option key={w.key} value={w.key}>
                    {w.name}
                  </option>
                ))}
                <option value="">{t("import.skip")}</option>
              </Select>
            </MapRow>
          ))}
        </MapTable>
      </Block>

      <Block title={t("import.statesPhases")} problems={problemsOf("states")}>
        {usedTypes.map((ut) => {
          const phases = catalog.types.find((x) => x.key === ut.key)?.phases ?? [];
          const srcTypes = Object.entries(m.types)
            .filter(([, v]) => v === ut.key)
            .map(([k]) => k);
          const states = a.states.filter((s) => s.types.some((x) => srcTypes.includes(x)));
          if (states.length === 0) return null;
          const initial = phases.find((p) => p.category === "todo")?.name ?? phases[0]?.name;
          return (
            <div key={ut.key} className="flex flex-col gap-1">
              <h4 className="label m-0 text-muted">{ut.name}</h4>
              <MapTable head={[t("import.stateSource"), t("import.phase")]}>
                {states.map((s) => {
                  const v = m.states[ut.key]?.[s.name] ?? "";
                  return (
                    <MapRow
                      key={s.name}
                      label={s.name}
                      count={s.count}
                      note={!v ? t("import.noMatch", { phase: initial ?? "" }) : undefined}
                    >
                      <Select
                        className={`field ${!v ? "border-flag" : ""}`}
                        value={v}
                        onChange={(e) =>
                          set({
                            states: {
                              ...m.states,
                              [ut.key]: { ...(m.states[ut.key] ?? {}), [s.name]: e.target.value },
                            },
                          })
                        }
                      >
                        <option value="">{t("import.none.option")}</option>
                        {phases.map((p) => (
                          <option key={p.id} value={p.name}>
                            {p.name}
                          </option>
                        ))}
                      </Select>
                    </MapRow>
                  );
                })}
              </MapTable>
            </div>
          );
        })}
      </Block>

      <UsersBlock analysis={a} m={m} catalog={catalog} set={set} problems={problemsOf("users")} />

      {a.fields.length > 0 && (
        <Block title={t("import.customFields")} problems={problemsOf("fields")}>
          <MapTable head={[t("import.fieldSource"), t("import.fieldTarget")]}>
            {a.fields.map((f) => (
              <MapRow
                key={f.name}
                label={f.name}
                count={f.count}
                note={`${dataTypeLabel(t, f.data_type)}${f.multi ? t("import.multiValues") : ""} · ${t("import.e.g.", { samples: f.samples.slice(0, 3).join(", ") })}`}
              >
                <FieldChooser
                  value={m.fields[f.name] ?? { mode: "ignore" }}
                  catalog={catalog}
                  onChange={(v) => set({ fields: { ...m.fields, [f.name]: v } })}
                />
              </MapRow>
            ))}
          </MapTable>
        </Block>
      )}

      {(a.priorities.length > 0 || a.labels_total > 0) && (
        <Block title={t("import.prioLabels")} problems={[...problemsOf("priority"), ...problemsOf("labels")]}>
          {a.priorities.length > 0 && (
            <PriorityChooser analysis={a} m={m} catalog={catalog} onChange={(priority) => set({ priority })} />
          )}
          {a.labels_total > 0 && (
            <div className="flex flex-col gap-2">
              <span className="text-[13px]">
                {t("import.labelsIntro", {
                  count: a.labels_total,
                  names: a.labels
                    .slice(0, 6)
                    .map((l) => l.name)
                    .join(", "),
                  more: a.labels_total > 6 ? "…" : "",
                })}
              </span>
              <FieldChooser value={m.labels} catalog={catalog} labels onChange={(labels) => set({ labels })} />
            </div>
          )}
        </Block>
      )}

      {a.sprints.length > 0 && m.include.sprints && (
        <Block title={t("import.sprints")} problems={problemsOf("sprints")}>
          {a.format === "csv" && <p className="m-0 text-[13px] text-muted">{t("import.sprintsCsv")}</p>}
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-[13px] tabular">
              <thead>
                <tr className="label">
                  <Th>{t("import.sprint.name")}</Th>
                  <Th right>{t("import.sprint.items")}</Th>
                  <Th>{t("import.sprint.state")}</Th>
                  <Th>{t("import.sprint.start")}</Th>
                  <Th>{t("import.sprint.end")}</Th>
                  <Th>{t("import.sprint.skip")}</Th>
                </tr>
              </thead>
              <tbody>
                {a.sprints.map((s) => {
                  const sp = m.sprints[s.name] ?? { state: "planned" };
                  const upd = (patch: Partial<typeof sp>) =>
                    set({ sprints: { ...m.sprints, [s.name]: { ...sp, ...patch } } });
                  return (
                    <tr key={s.name} className="border-b border-hair">
                      <Td>{s.name}</Td>
                      <Td right mono>
                        {s.count}
                        {s.open > 0 && <span className="text-muted">{t("import.sprint.open", { count: s.open })}</span>}
                      </Td>
                      <Td>
                        <Select
                          className="field w-auto"
                          value={sp.state}
                          onChange={(e) => upd({ state: e.target.value as typeof sp.state })}
                        >
                          <option value="planned">{t("import.sprint.planned")}</option>
                          <option value="active">{t("import.sprint.active")}</option>
                          <option value="closed">{t("import.sprint.closed")}</option>
                        </Select>
                      </Td>
                      <Td>
                        <input
                          className="field w-auto font-mono"
                          type="date"
                          value={sp.start ?? ""}
                          onChange={(e) => upd({ start: e.target.value || undefined })}
                        />
                      </Td>
                      <Td>
                        <input
                          className="field w-auto font-mono"
                          type="date"
                          value={sp.end ?? ""}
                          onChange={(e) => upd({ end: e.target.value || undefined })}
                        />
                      </Td>
                      <Td>
                        <input
                          type="checkbox"
                          aria-label={t("import.sprint.skipLabel", { name: s.name })}
                          checked={!!sp.skip}
                          onChange={(e) => upd({ skip: e.target.checked })}
                        />
                      </Td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </Block>
      )}

      {a.link_types.length > 0 && m.include.links && (
        <Block title={t("import.linksRel")} problems={problemsOf("links")}>
          <MapTable head={[t("import.linkType"), t("import.relation")]}>
            {a.link_types.map((l) => (
              <MapRow key={l.name} label={l.name} count={l.count}>
                <Select
                  className="field"
                  value={m.links[l.name] ?? ""}
                  onChange={(e) => set({ links: { ...m.links, [l.name]: e.target.value } })}
                >
                  {catalog.relations.map((r) => (
                    <option key={r.key} value={r.key}>
                      {r.name} ({r.key})
                    </option>
                  ))}
                  <option value="">{t("import.skip")}</option>
                </Select>
              </MapRow>
            ))}
          </MapTable>
        </Block>
      )}

      <Block title={t("import.carry")}>
        <div className="flex flex-wrap gap-x-6 gap-y-2">
          {(
            [
              ["comments", t("import.inc.comments", { n: a.comments })],
              ["worklogs", t("import.inc.worklogs", { n: a.worklogs })],
              ["links", t("import.inc.links", { n: a.links })],
              ["sprints", t("import.inc.sprints", { n: a.sprints.length })],
              ...(a.format === "api"
                ? ([["attachments", t("import.inc.attachments", { n: a.attachments })]] as const)
                : []),
            ] as const
          ).map(([k, label]) => (
            <label key={k} className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={m.include[k]}
                onChange={(e) => set({ include: { ...m.include, [k]: e.target.checked } })}
              />
              {label}
            </label>
          ))}
        </div>
        {a.format === "csv" && a.attachments > 0 && (
          <p className="m-0 text-[13px] text-muted">{t("import.csvAttachments")}</p>
        )}
      </Block>

      {problems.length > 0 && (
        <div role="alert" className="flex flex-col gap-1 border-l-2 border-danger px-3 text-[13px]">
          <span className="font-semibold text-danger">{t("import.toFix")}</span>
          {problems.map((p, i) => (
            <span key={i}>
              {p.item ? <span className="font-semibold">{p.item}: </span> : null}
              {p.message}
            </span>
          ))}
        </div>
      )}
      <div className="flex flex-wrap items-center gap-3 border-t border-hair pt-4">
        <button type="button" className="btn btn-primary" disabled={preview.isPending} onClick={() => preview.mutate()}>
          {preview.isPending ? t("import.trying") : t("import.tryNoSave")}
        </button>
        <button type="button" className="btn" disabled={save.isPending} onClick={() => save.mutate()}>
          {save.isSuccess && !save.isPending ? t("import.mappingSaved") : t("import.saveMapping")}
        </button>
        <span className="flex flex-wrap items-center gap-2">
          <input
            className="field w-48"
            aria-label={t("import.profileName")}
            placeholder={t("import.profileNamePh")}
            value={profileName}
            onChange={(e) => setProfileName(e.target.value)}
          />
          <button
            type="button"
            className="btn py-1.5"
            disabled={!profileName.trim() || saveProfile.isPending}
            onClick={() => saveProfile.mutate()}
          >
            {saveProfile.isSuccess ? t("import.profileSaved") : t("import.saveProfile")}
          </button>
        </span>
      </div>
      <MutError errors={[preview.error, save.error, saveProfile.error]} />
    </section>
  );
}

function Block({ title, children, problems }: { title: string; children: ReactNode; problems?: Problem[] }) {
  return (
    <div className="flex flex-col gap-3">
      <h3 className="m-0 border-b border-hair pb-1 text-[15px] font-semibold">{title}</h3>
      {children}
      {problems && problems.length > 0 && (
        <ul className="m-0 pl-5 text-[13px] text-danger">
          {problems.map((p, i) => (
            <li key={i}>
              {p.item ? `${p.item}: ` : ""}
              {p.message}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function MapTable({ head, children }: { head: [string, string]; children: ReactNode }) {
  return (
    <div className="flex max-w-[880px] flex-col">
      <div className="label hidden grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] gap-3 border-b-2 border-rule pb-1 text-muted sm:grid">
        <span>{head[0]}</span>
        <span>{head[1]}</span>
      </div>
      {children}
    </div>
  );
}

function MapRow({
  label,
  count,
  note,
  children,
}: {
  label: string;
  count?: number;
  note?: string;
  children: ReactNode;
}) {
  return (
    <div className="grid grid-cols-1 items-center gap-1.5 border-b border-hair py-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] sm:gap-3">
      <div className="flex min-w-0 flex-col">
        <span className="break-words">
          {label}
          {count != null && <span className="ml-1.5 font-mono text-[12px] text-muted tabular">{fmtNumber(count)}</span>}
        </span>
        {note && <span className="text-[12px] text-muted">{note}</span>}
      </div>
      <div className="flex min-w-0 flex-col gap-1.5">{children}</div>
    </div>
  );
}

function ColumnsBlock({
  header,
  columns,
  roles,
  open,
  problems,
  onChange,
}: {
  header: string[];
  columns: string[];
  roles: Record<string, string>;
  open: boolean;
  problems: Problem[];
  onChange: (c: string[]) => void;
}) {
  const t = useT();
  const fixed = Object.entries(roles).sort((x, y) => x[1].localeCompare(y[1], loc()));
  return (
    <details open={open || problems.length > 0} className="flex flex-col gap-3">
      <summary className="cursor-pointer text-[15px] font-semibold">
        {t("import.columnsTitle", { count: header.length })}
      </summary>
      <p className="m-0 mt-2 text-[13px] text-muted">{t("import.columnsNote")}</p>
      <MapTable head={[t("import.column"), t("import.role")]}>
        {header.map((h, i) => {
          const v = columns[i] ?? "ignore";
          const custom = "custom:" + h;
          return (
            <MapRow key={i} label={h || t("import.columnN", { n: i + 1 })}>
              <Select
                className="field"
                value={v}
                onChange={(e) => {
                  const next = [...columns];
                  next[i] = e.target.value;
                  onChange(next);
                }}
              >
                {fixed.map(([k, name]) => (
                  <option key={k} value={k}>
                    {name}
                  </option>
                ))}
                <option value={custom}>{t("import.customField", { name: h })}</option>
                {v !== custom && !roles[v] && (
                  <option value={v}>
                    {v
                      .replace("link_out:", t("import.role.linkOut"))
                      .replace("link_in:", t("import.role.linkIn"))
                      .replace("custom:", t("import.role.custom"))}
                  </option>
                )}
              </Select>
            </MapRow>
          );
        })}
      </MapTable>
      {problems.length > 0 && (
        <ul className="m-0 pl-5 text-[13px] text-danger">
          {problems.map((p, i) => (
            <li key={i}>{p.message}</li>
          ))}
        </ul>
      )}
    </details>
  );
}

function UsersBlock({
  analysis,
  m,
  catalog,
  set,
  problems,
}: {
  analysis: Analysis;
  m: Mapping;
  catalog: Catalog;
  set: (p: Partial<Mapping>) => void;
  problems: Problem[];
}) {
  const t = useT();
  const [inviting, setInviting] = useState<string | null>(null);
  const missing = analysis.users.filter((u) => m.users[u.ref]?.mode !== "member").length;
  return (
    <Block title={t("import.people")} problems={problems}>
      <p className="m-0 text-[13px] text-muted">
        {t("import.peopleNote", {
          missing: missing > 0 ? t("import.peopleMissing", { count: missing }) : "",
        })}
      </p>
      <MapTable head={[t("import.personSource"), t("import.member")]}>
        {analysis.users.map((u) => {
          const tg = m.users[u.ref] ?? { mode: "none" };
          const value = tg.mode === "member" ? `member:${tg.member_id}` : tg.mode;
          return (
            <MapRow
              key={u.ref}
              label={u.name}
              count={u.count}
              note={[u.ref !== u.name ? u.ref : "", u.email ?? ""].filter(Boolean).join(" · ") || undefined}
            >
              <Select
                className={`field ${tg.mode !== "member" ? "border-flag" : ""}`}
                value={value}
                onChange={(e) => {
                  const v = e.target.value;
                  const next = v.startsWith("member:")
                    ? { mode: "member" as const, member_id: v.slice(7) }
                    : { mode: v as "placeholder" | "none" };
                  set({ users: { ...m.users, [u.ref]: next } });
                }}
              >
                <option value="placeholder">{t("import.placeholderMember")}</option>
                <option value="none">{t("import.noneEmpty")}</option>
                {catalog.members.map((mm) => (
                  <option key={mm.id} value={`member:${mm.id}`}>
                    {mm.name}
                    {mm.status === "invited" ? t("import.invitedSuffix") : ""}
                  </option>
                ))}
              </Select>
              {tg.mode !== "member" &&
                (inviting === u.ref ? (
                  <InviteForm
                    user={u}
                    onDone={(memberID) => {
                      setInviting(null);
                      if (memberID) set({ users: { ...m.users, [u.ref]: { mode: "member", member_id: memberID } } });
                    }}
                  />
                ) : (
                  <button
                    type="button"
                    className="self-start text-[12.5px] text-accent underline"
                    onClick={() => setInviting(u.ref)}
                  >
                    {t("import.inviteAs")}
                  </button>
                ))}
            </MapRow>
          );
        })}
      </MapTable>
    </Block>
  );
}

function InviteForm({ user, onDone }: { user: { name: string; email?: string }; onDone: (memberID?: string) => void }) {
  const t = useT();
  const [email, setEmail] = useState(user.email ?? "");
  const [name, setName] = useState(user.name);
  const qc = useQueryClient();
  const invite = useMutation({
    mutationFn: async () => {
      const roles = await adminApi.roles();
      const editor = roles.items.find((r) => r.key === "editor");
      return adminApi.addMember({
        email,
        display_name: name,
        member_type: "standard",
        mode: "invite",
        role_ids: editor ? [editor.id] : [],
        group_ids: [],
      });
    },
    onSuccess: async (res) => {
      await qc.invalidateQueries({ queryKey: ["imports", "catalog"] });
      onDone(res.member_id);
    },
  });
  return (
    <form
      className="flex flex-wrap items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        invite.mutate();
      }}
    >
      <input
        className="field w-44"
        aria-label={t("import.inviteName")}
        value={name}
        onChange={(e) => setName(e.target.value)}
        required
      />
      <input
        className="field w-52"
        aria-label={t("import.inviteEmail")}
        type="email"
        placeholder={t("import.inviteEmailPh")}
        value={email}
        onChange={(e) => setEmail(e.target.value)}
        required
      />
      <button className="btn btn-primary py-1" disabled={invite.isPending}>
        {t("import.invite")}
      </button>
      <button type="button" className="btn py-1" onClick={() => onDone()}>
        {t("import.cancel")}
      </button>
      <MutError errors={[invite.error]} />
      <span className="w-full text-[12px] text-muted">{t("import.inviteNote")}</span>
    </form>
  );
}

function FieldChooser({
  value,
  catalog,
  labels,
  onChange,
}: {
  value: FieldTarget;
  catalog: Catalog;
  labels?: boolean;
  onChange: (v: FieldTarget) => void;
}) {
  const t = useT();
  const fields = catalog.fields.filter((f) => !labels || f.data_type === "enum" || f.data_type === "string");
  return (
    <div className="flex flex-col gap-1.5">
      <Select
        className="field"
        value={value.mode === "existing" ? `existing:${value.key}` : value.mode}
        onChange={(e) => {
          const v = e.target.value;
          if (v.startsWith("existing:")) onChange({ mode: "existing", key: v.slice(9) });
          else if (v === "new")
            onChange(
              labels
                ? {
                    mode: "new",
                    key: t("import.labelsKey"),
                    name: t("import.labelsName"),
                    data_type: "enum",
                    multi: true,
                  }
                : {
                    mode: "new",
                    key: value.key ?? "",
                    name: value.name ?? "",
                    data_type: value.data_type ?? "string",
                    multi: value.multi,
                  },
            );
          else onChange({ mode: "ignore" });
        }}
      >
        <option value="ignore">{t("import.skip")}</option>
        <option value="new">{t("import.newField")}</option>
        <optgroup label={t("import.existingFields")}>
          {fields.map((f) => (
            <option key={f.key} value={`existing:${f.key}`}>
              {f.name} ({dataTypeLabel(t, f.data_type)}
              {f.multi ? t("import.multiple") : ""})
            </option>
          ))}
        </optgroup>
      </Select>
      {value.mode === "new" && (
        <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
          <input
            className="field"
            aria-label={t("import.fieldName")}
            placeholder={t("import.fieldNamePh")}
            value={value.name ?? ""}
            onChange={(e) => onChange({ ...value, name: e.target.value })}
          />
          <input
            className="field font-mono"
            aria-label={t("import.fieldKey")}
            placeholder={t("import.fieldKeyPh")}
            value={value.key ?? ""}
            onChange={(e) => onChange({ ...value, key: e.target.value.toLowerCase().replace(/[^a-z0-9_]/g, "_") })}
          />
          {!labels && (
            <Select
              className="field"
              aria-label={t("import.dataType")}
              value={value.data_type ?? "string"}
              onChange={(e) => onChange({ ...value, data_type: e.target.value })}
            >
              {catalog.data_types.map((d) => (
                <option key={d} value={d}>
                  {dataTypeLabel(t, d)}
                </option>
              ))}
            </Select>
          )}
          {!labels && (
            <label className="flex items-center gap-2 text-[13px]">
              <input
                type="checkbox"
                checked={!!value.multi}
                onChange={(e) => onChange({ ...value, multi: e.target.checked })}
              />
              {t("import.multiValue")}
            </label>
          )}
        </div>
      )}
    </div>
  );
}

function PriorityChooser({
  analysis,
  m,
  catalog,
  onChange,
}: {
  analysis: Analysis;
  m: Mapping;
  catalog: Catalog;
  onChange: (p: Mapping["priority"]) => void;
}) {
  const t = useT();
  const enums = catalog.fields.filter((f) => f.data_type === "enum" && !f.multi);
  const field = enums.find((f) => f.key === m.priority.field);
  return (
    <div className="flex flex-col gap-2">
      <Field label={t("import.prioField")}>
        <Select
          className="field w-auto min-w-52"
          value={m.priority.field}
          onChange={(e) => onChange({ field: e.target.value, values: {} })}
        >
          <option value="">{t("import.skip")}</option>
          {enums.map((f) => (
            <option key={f.key} value={f.key}>
              {f.name}
            </option>
          ))}
        </Select>
      </Field>
      {field && (
        <MapTable head={[t("import.prioSource"), t("import.option")]}>
          {analysis.priorities.map((p) => (
            <MapRow key={p.name} label={p.name} count={p.count}>
              <Select
                className="field"
                value={m.priority.values?.[p.name] ?? ""}
                onChange={(e) =>
                  onChange({ ...m.priority, values: { ...(m.priority.values ?? {}), [p.name]: e.target.value } })
                }
              >
                <option value="">{t("import.prioAuto", { name: p.name })}</option>
                {(field.options ?? []).map((o) => (
                  <option key={o} value={o}>
                    {o}
                  </option>
                ))}
              </Select>
            </MapRow>
          ))}
        </MapTable>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------
// Anteprima, esecuzione e report

function reportStats(r: Report, t: ReturnType<typeof useT>): [string, number | string][] {
  return [
    [r.dry_run ? t("import.rs.toCreate") : t("import.rs.created"), r.created],
    [r.dry_run ? t("import.rs.toUpdate") : t("import.rs.updated"), r.updated],
    [t("import.rs.errors"), r.errors],
    [t("import.rs.warnings"), r.warnings],
    [t("import.rs.hierarchy"), r.hierarchy],
    [t("import.rs.comments"), r.comments],
    [t("import.rs.worklogs"), r.worklogs],
    [t("import.rs.relations"), r.relations],
    [t("import.rs.sprints"), r.sprints],
    [t("import.rs.attachments"), r.attachments + r.attachment_links],
  ];
}

function PreviewSection({
  run,
  editing,
  onEdit,
  onStarted,
}: {
  run: Run;
  editing: boolean;
  onEdit: () => void;
  onStarted: () => void;
}) {
  const t = useT();
  const r = run.report!;
  const [token, setToken] = useState("");
  const start = useSingleSubmission({
    mutationFn: () => importApi.start(run.id, token ? { token } : undefined),
    onSuccess: onStarted,
  });
  const types = Object.entries(r.by_type).filter(([, n]) => n > 0);
  return (
    <section className="flex flex-col gap-4" aria-live="polite">
      <SectionTitle aside={<span className="text-[12px] text-muted">{t("import.previewAside")}</span>}>
        {t("import.previewTitle")}
      </SectionTitle>
      <Stats items={reportStats(r, t)} danger={[t("import.rs.errors")]} />
      <div className="flex flex-wrap gap-x-6 gap-y-1 text-[13px]">
        <span>
          <Trans
            k="import.spaceIs"
            slots={{
              key: <span className="font-mono">{r.space}</span>,
              new: r.space_new ? t("import.spaceNew") : "",
            }}
          />
        </span>
        {types.length > 0 && <span>{types.map(([t, n]) => `${n} ${t}`).join(", ")}</span>}
        {r.skipped > 0 && <span className="text-muted">{t("import.skipped", { count: r.skipped })}</span>}
        {r.fields_created.length > 0 && <span>{t("import.newFields", { names: r.fields_created.join(", ") })}</span>}
        {r.options_created > 0 && <span>{t("import.newOptions", { count: r.options_created })}</span>}
        {r.placeholder && <span>{t("import.placeholderIs", { name: r.placeholder })}</span>}
      </div>
      <p className={`m-0 text-[13px] ${r.trial === "ok" ? "text-ok" : "text-danger"}`}>
        {r.trial === "ok" ? t("import.trialOk") : t("import.trialOther", { result: r.trial ?? t("import.trialNone") })}
      </p>
      <p className="m-0 max-w-[760px] text-[13px] text-muted">{t("import.noHistory")}</p>
      <Messages list={r.messages} />
      <RowErrors errors={run.errors} />
      <div className="flex flex-wrap items-end gap-3 border-t border-hair pt-4">
        {run.needs_token && run.mapping?.include.attachments && (
          <Field label={t("import.tokenAttach")}>
            <input
              className="field font-mono"
              type="password"
              autoComplete="off"
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          </Field>
        )}
        <button
          type="button"
          className="btn btn-primary"
          disabled={start.isPending || r.created + r.updated === 0}
          onClick={() => start.mutate()}
        >
          {t("import.importN", { count: r.created + r.updated })}
        </button>
        <button type="button" className="btn" onClick={onEdit}>
          {editing ? t("import.closeMapping") : t("import.changeMapping")}
        </button>
        {r.errors > 0 && <span className="text-[13px] text-muted">{t("import.errorsSkipped")}</span>}
      </div>
      <MutError errors={[start.error]} />
    </section>
  );
}

function RunningSection({ run, onResumed }: { run: Run; onResumed: () => void }) {
  const t = useT();
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>
        {run.progress.phase === "rolling_back" ? t("import.running.rollback") : t("import.running.title")}
      </SectionTitle>
      {run.interrupted ? (
        <div role="alert" className="flex flex-col gap-2 border-l-2 border-flag px-4 py-2">
          <span className="font-semibold">{t("import.running.interrupted")}</span>
          <span className="text-[13px] text-muted">{t("import.running.interruptedNote")}</span>
          <ResumeControls run={run} onDone={onResumed} />
        </div>
      ) : (
        <>
          <ProgressBar p={run.progress} />
          <p className="m-0 text-[13px] text-muted">{t("import.running.note")}</p>
        </>
      )}
    </section>
  );
}

function ReportSection({ run, onDone }: { run: Run; onDone: () => void }) {
  const t = useT();
  const r = run.report!;
  const rollback = useMutation({ mutationFn: () => importApi.rollback(run.id), onSuccess: onDone });
  const rb = r.rollback;
  return (
    <section className="flex flex-col gap-4">
      <SectionTitle
        aside={
          <span className="font-mono text-[12px] text-muted">
            {t("import.seconds", { value: fmtNumber(r.duration_ms / 1000, { maximumFractionDigits: 1 }) })}
          </span>
        }
      >
        {t("import.report")}
      </SectionTitle>
      <Stats items={reportStats(r, t)} danger={[t("import.rs.errors")]} />
      {run.space_key && run.status === "done" && (
        <div className="flex flex-wrap gap-3">
          <Link className="btn no-underline" to="/delivery/board" search={{ space: run.space_key, sprint: "all" }}>
            {t("import.openBoard", { key: run.space_key })}
          </Link>
          <Link className="btn no-underline" to="/delivery/backlog" search={{ space: run.space_key }}>
            {t("import.backlog")}
          </Link>
        </div>
      )}
      <Messages list={r.messages} />
      <RowErrors errors={run.errors} />
      {rb && (
        <div className="flex flex-col gap-2">
          <h3 className="m-0 text-[15px] font-semibold">{t("import.rollbackTitle")}</h3>
          <Stats
            items={[
              [t("import.rb.deleted"), rb.deleted],
              [t("import.rb.keptModified"), rb.kept_modified],
              [t("import.rb.keptUpdated"), rb.kept_updated],
              [t("import.rb.comments"), rb.comments],
              [t("import.rb.worklogs"), rb.worklogs],
              [t("import.rb.fields"), rb.fields],
            ]}
          />
          {rb.not_reverted > 0 && (
            <p className="m-0 text-[13px] text-muted">{t("import.rb.notReverted", { count: rb.not_reverted })}</p>
          )}
          {rb.space_deleted && <p className="m-0 text-[13px] text-muted">{t("import.rb.spaceDeleted")}</p>}
        </div>
      )}
      {run.status === "done" && (
        <div className="flex flex-col gap-2 border-t border-hair pt-4">
          <p className="m-0 max-w-[760px] text-[13px] text-muted">{t("import.rollbackNote")}</p>
          <div>
            <ConfirmButton
              label={t("import.cancelImport")}
              confirm={t("import.cancelConfirm")}
              danger
              pending={rollback.isPending}
              onConfirm={() => rollback.mutate()}
            />
          </div>
          <MutError errors={[rollback.error]} />
        </div>
      )}
    </section>
  );
}

function Messages({ list }: { list: string[] }) {
  if (list.length === 0) return null;
  return (
    <ul className="m-0 flex flex-col gap-1 pl-5 text-[13px] text-flag">
      {list.map((m, i) => (
        <li key={i}>{m}</li>
      ))}
    </ul>
  );
}

function RowErrors({ errors }: { errors: RowError[] }) {
  const t = useT();
  const [level, setLevel] = useState<"all" | "error" | "warning">("all");
  const [limit, setLimit] = useState(50);
  useEffect(() => setLimit(50), [level]);
  if (errors.length === 0) return null;
  const list = errors.filter((e) => level === "all" || e.level === level);
  const nErr = errors.filter((e) => e.level === "error").length;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-3">
        <h3 className="m-0 text-[15px] font-semibold">{t("import.rows.title")}</h3>
        <Select
          className="field w-auto py-1"
          aria-label={t("import.rows.filter")}
          value={level}
          onChange={(e) => setLevel(e.target.value as typeof level)}
        >
          <option value="all">{t("import.rows.all", { n: errors.length })}</option>
          <option value="error">{t("import.rows.errors", { n: nErr })}</option>
          <option value="warning">{t("import.rows.warnings", { n: errors.length - nErr })}</option>
        </Select>
      </div>
      <Table
        head={
          <>
            <Th>{t("import.rows.line")}</Th>
            <Th>{t("import.rows.key")}</Th>
            <Th hide="hidden sm:table-cell">{t("import.rows.field")}</Th>
            <Th>{t("import.rows.problem")}</Th>
          </>
        }
      >
        {list.slice(0, limit).map((e, i) => (
          <tr key={i} className="border-b border-hair">
            <Td mono>{e.line ?? "—"}</Td>
            <Td mono>{e.key ?? "—"}</Td>
            <Td hide="hidden sm:table-cell">{e.field ?? "—"}</Td>
            <Td className={e.level === "error" ? "text-danger" : ""}>
              {e.level === "error" && <span className="font-semibold">{t("import.rows.error")}</span>}
              {e.message}
            </Td>
          </tr>
        ))}
      </Table>
      {list.length > limit && (
        <button
          type="button"
          className="self-start text-[12.5px] text-accent underline"
          onClick={() => setLimit(limit + 200)}
        >
          {t("import.rows.more", { n: list.length - limit })}
        </button>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------
// Pezzi comuni

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex min-w-0 flex-col gap-1">
      <span className="label text-muted">{label}</span>
      {children}
    </label>
  );
}

function Th({ children, right, hide }: { children?: ReactNode; right?: boolean; hide?: string }) {
  return (
    <th
      scope="col"
      className={`border-b-2 border-rule px-2 py-1.5 first:pl-0 ${right ? "text-right" : "text-left"} ${hide ?? ""}`}
    >
      {children}
    </th>
  );
}

function Td({
  children,
  right,
  mono,
  hide,
  className,
}: {
  children?: ReactNode;
  right?: boolean;
  mono?: boolean;
  hide?: string;
  className?: string;
}) {
  return (
    <td
      className={`px-2 py-1.5 align-top first:pl-0 ${right ? "text-right" : ""} ${mono ? "font-mono" : ""} ${hide ?? ""} ${className ?? ""}`}
    >
      {children}
    </td>
  );
}

function Table({ head, children, empty }: { head: ReactNode; children: ReactNode; empty?: string }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-[13px] tabular">
        <thead>
          <tr className="label">{head}</tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
      {empty && <p className="m-0 py-2 text-muted">{empty}</p>}
    </div>
  );
}
