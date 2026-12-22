// Migrazione da ALM con lo storico (/test/migration): scegli integrazione e progetto, guarda
// l'anteprima (quante cartelle, casi, passi, test set, esecuzioni, difetti), abbina chi ha
// eseguito i test alle persone di Regia, scegli spazio e applicazione e avvia. La migrazione gira
// in background: la pagina ne mostra fase e numeri, e permette di fermarla, rieseguirla o
// annullarla. Alla fine propone di passare l'applicazione a Regia come strumento dei test.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { testingApi, type ImportInput, type ImportPreview, type ImportView } from "../../api/testingApi";
import { TestNav } from "./ui";

const COUNT_KEYS = [
  "test-folders",
  "tests",
  "design-steps",
  "test-sets",
  "test-instances",
  "runs",
  "defects",
  "attachments",
] as const;
const RESULT_KEYS = [
  "folders",
  "cases",
  "cases_existing",
  "steps",
  "sets",
  "items",
  "runs",
  "run_steps",
  "defects",
  "bugs",
  "attachments",
] as const;

export function MigrationPage() {
  const t = useT();
  const list = useQuery({
    queryKey: ["testing", "imports"],
    queryFn: testingApi.imports,
    refetchInterval: (q) =>
      q.state.data?.items.some((i) => i.status === "queued" || i.status === "running") ? 2000 : false,
  });
  return (
    <div>
      <PageHeader path={t("testing.path")} title={t("testing.migration.title")} aiuto={t("testing.migration.intro")} />
      <div className="flex max-w-[960px] flex-col gap-6 px-4 pb-8 md:px-7">
        <TestNav active="migrazione" />
        <NewImport />
        <section className="flex flex-col gap-2" aria-label={t("testing.migration.list")}>
          <SectionTitle>{t("testing.migration.list")}</SectionTitle>
          {list.isPending && <Loading />}
          <ErrorNote error={list.error} />
          {list.data?.items.length === 0 && <p className="m-0 text-muted">{t("testing.migration.none")}</p>}
          <ul className="m-0 flex list-none flex-col gap-3 p-0">
            {(list.data?.items ?? []).map((i) => (
              <ImportRow key={i.id} v={i} />
            ))}
          </ul>
        </section>
      </div>
    </div>
  );
}

function NewImport() {
  const t = useT();
  const qc = useQueryClient();
  const sources = useQuery({ queryKey: ["testing", "import-sources"], queryFn: testingApi.importSources });
  const spaces = useQuery({ queryKey: ["testing", "spaces"], queryFn: testingApi.spaces });
  const [integration, setIntegration] = useState("");
  const [project, setProject] = useState("");
  const [space, setSpace] = useState("");
  const [app, setApp] = useState("");
  const [from, setFrom] = useState("");
  const [runs, setRuns] = useState(true);
  const [runSteps, setRunSteps] = useState(true);
  const [defects, setDefects] = useState(true);
  const [users, setUsers] = useState<Record<string, string>>({});
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const src = sources.data?.items ?? [];
  const integ = integration || src[0]?.id || "";
  const projects = src.find((s) => s.id === integ)?.projects ?? [];
  const proj = project || projects[0] || "";
  const sp = space || (spaces.data?.items.find((s) => s.write) ?? spaces.data?.items[0])?.key || "";
  const input = (): ImportInput => ({
    integration: integ,
    project: proj,
    space: sp,
    application: app || undefined,
    options: { history_from: from || undefined, runs, run_steps: runs && runSteps, defects, users },
  });
  const pv = useMutation({
    mutationFn: () => testingApi.importPreview(input()),
    onSuccess: (r) => {
      setPreview(r);
      const u: Record<string, string> = {};
      for (const x of r.users) if (x.member_id) u[x.login] = x.member_id;
      setUsers(u);
    },
  });
  const start = useSingleSubmission({
    mutationFn: () => testingApi.startImport(input()),
    onSuccess: () => {
      setPreview(null);
      void qc.invalidateQueries({ queryKey: ["testing", "imports"] });
    },
  });
  if (sources.isPending) return <Loading />;
  if (src.length === 0)
    return (
      <p className="m-0 border border-rule p-3">
        {t("testing.migration.noSource")} <Link to="/settings/integrations/alm">{t("testing.config.almLink")}</Link>
      </p>
    );
  return (
    <section className="flex flex-col gap-3 border border-rule p-3" aria-label={t("testing.migration.new")}>
      <SectionTitle>{t("testing.migration.new")}</SectionTitle>
      <div className="grid gap-3 md:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.migration.integration")}</span>
          <Select
            className="field"
            value={integ}
            onChange={(e) => (setIntegration(e.target.value), setProject(""), setPreview(null))}
          >
            {src.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.migration.project")}</span>
          <Select className="field" value={proj} onChange={(e) => (setProject(e.target.value), setPreview(null))}>
            {projects.map((p) => (
              <option key={p} value={p}>
                {p}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.migration.space")}</span>
          <Select className="field" value={sp} onChange={(e) => setSpace(e.target.value)}>
            {(spaces.data?.items ?? []).map((s) => (
              <option key={s.key} value={s.key}>
                {s.name} ({s.key})
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.case.application")}</span>
          <EntitySelect
            kind="application"
            className="field"
            noneLabel={t("testing.case.noApplication")}
            value={app}
            onChange={(v) => setApp(v)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.migration.from")}</span>
          <input
            className="field"
            type="date"
            value={from}
            onChange={(e) => (setFrom(e.target.value), setPreview(null))}
          />
          <span className="text-[12px] text-muted">{t("testing.migration.fromHint")}</span>
        </label>
        <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
          <legend className="label mb-1">{t("testing.migration.what")}</legend>
          <label className="flex items-center gap-2">
            <input type="checkbox" checked disabled /> {t("testing.migration.plan")}
          </label>
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={runs} onChange={(e) => setRuns(e.target.checked)} />{" "}
            {t("testing.migration.runs")}
          </label>
          <label className="flex items-center gap-2 pl-5">
            <input
              type="checkbox"
              checked={runs && runSteps}
              disabled={!runs}
              onChange={(e) => setRunSteps(e.target.checked)}
            />{" "}
            {t("testing.migration.runSteps")}
          </label>
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={defects} onChange={(e) => setDefects(e.target.checked)} />{" "}
            {t("testing.migration.defects")}
          </label>
        </fieldset>
      </div>
      <ErrorNote error={pv.error ?? start.error} />
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn" disabled={!integ || !proj || pv.isPending} onClick={() => pv.mutate()}>
          {pv.isPending ? t("testing.migration.reading") : t("testing.migration.preview")}
        </button>
        {preview && (
          <button
            type="button"
            className="btn btn-primary"
            disabled={!sp || start.isPending}
            onClick={() => start.mutate()}
          >
            {t("testing.migration.start")}
          </button>
        )}
      </div>
      {preview && <PreviewBox p={preview} users={users} setUsers={setUsers} />}
    </section>
  );
}

function PreviewBox({
  p,
  users,
  setUsers,
}: {
  p: ImportPreview;
  users: Record<string, string>;
  setUsers: (u: Record<string, string>) => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3" role="region" aria-label={t("testing.migration.previewTitle")}>
      <span className="label">{t("testing.migration.previewTitle")}</span>
      <dl className="m-0 grid grid-cols-2 gap-x-4 gap-y-1 text-[13px] md:grid-cols-4">
        {COUNT_KEYS.map((k) => (
          <div key={k} className="flex flex-col">
            <dt className="text-muted">{t(`testing.migration.coll.${k}`)}</dt>
            <dd className="m-0 font-mono tabular">
              {p.counts[k] == null ? "—" : p.counts[k] < 0 ? t("testing.migration.unreadable") : p.counts[k]}
            </dd>
          </div>
        ))}
      </dl>
      {(p.existing.cases > 0 || p.existing.runs > 0) && (
        <p className="m-0 text-[12.5px] text-flag">
          {t("testing.migration.existing", { cases: p.existing.cases, runs: p.existing.runs })}
        </p>
      )}
      {p.users.length > 0 && (
        <div className="flex flex-col gap-2">
          <span className="label">{t("testing.migration.people")}</span>
          <span className="text-[12px] text-muted">{t("testing.migration.peopleHint")}</span>
          <ul className="m-0 flex list-none flex-col p-0">
            {p.users.map((u) => (
              <li
                key={u.login}
                className="grid items-center gap-2 border-b border-hair py-1.5 md:grid-cols-[minmax(0,1fr)_16rem]"
              >
                <span className="min-w-0 break-words">
                  <span className="font-mono text-[12.5px]">{u.login}</span>{" "}
                  <span className="text-[12px] text-muted">{t("testing.migration.peopleRuns", { count: u.runs })}</span>
                </span>
                <EntitySelect
                  kind="member"
                  className="field py-0.5"
                  aria-label={t("testing.migration.peopleFor", { login: u.login })}
                  noneLabel={t("testing.migration.peopleNone")}
                  hints={u.member_id ? { [u.member_id]: u.member_name } : undefined}
                  value={users[u.login] ?? ""}
                  onChange={(v) => setUsers({ ...users, [u.login]: v })}
                />
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function ImportRow({ v }: { v: ImportView }) {
  const t = useT();
  const qc = useQueryClient();
  const act = useMutation({
    mutationFn: (a: "cancel" | "retry" | "rollback") => testingApi.importAction(v.id, a),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["testing"] }),
  });
  const toNative = useMutation({
    mutationFn: () => testingApi.setAppSource(v.application!.id, "native"),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["testing", "settings"] }),
  });
  const [confirm, setConfirm] = useState(false);
  const running = v.status === "queued" || v.status === "running";
  const tone =
    v.status === "done" ? "text-ok" : v.status === "failed" ? "text-danger" : running ? "text-accent" : "text-muted";
  return (
    <li className="flex flex-col gap-2 border border-hair p-3">
      <span className="flex flex-wrap items-baseline gap-2">
        <span className="font-mono text-[13px] font-semibold">
          {v.domain}/{v.project}
        </span>
        <span className="text-[12px] text-muted">
          → {v.space}
          {v.application && <> · {v.application.title}</>}
        </span>
        <span className={`ml-auto text-[12.5px] font-semibold ${tone}`} role="status">
          {t(`testing.migration.status.${v.status}`)}
          {running && v.phase && <> · {t(`testing.migration.phase.${v.phase as "folders"}`)}</>}
        </span>
      </span>
      <span className="text-[12px] text-muted">
        {v.created_by} · {date(v.created_at)}
        {v.finished_at && <> → {date(v.finished_at)}</>}
      </span>
      <dl className="m-0 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
        {RESULT_KEYS.filter((k) => (v.counts[k] ?? 0) > 0).map((k) => (
          <div key={k} className="flex gap-1">
            <dt className="text-muted">{t(`testing.migration.res.${k}`)}</dt>
            <dd className="m-0 font-mono tabular">{v.counts[k]}</dd>
          </div>
        ))}
      </dl>
      {v.error && <p className="m-0 text-[12.5px] text-danger">{v.error}</p>}
      <ErrorNote error={act.error ?? toNative.error} />
      <div className="flex flex-wrap gap-2">
        {running && (
          <button
            type="button"
            className="btn py-1 text-[12.5px]"
            disabled={act.isPending}
            onClick={() => act.mutate("cancel")}
          >
            {t("testing.migration.cancel")}
          </button>
        )}
        {!running && v.status !== "rolled_back" && (
          <>
            <button
              type="button"
              className="btn py-1 text-[12.5px]"
              disabled={act.isPending}
              onClick={() => act.mutate("retry")}
            >
              {t("testing.migration.retry")}
            </button>
            {confirm ? (
              <button
                type="button"
                className="btn py-1 text-[12.5px] text-danger"
                disabled={act.isPending}
                onClick={() => act.mutate("rollback")}
              >
                {t("testing.migration.rollbackConfirm")}
              </button>
            ) : (
              <button type="button" className="btn py-1 text-[12.5px]" onClick={() => setConfirm(true)}>
                {t("testing.migration.rollback")}
              </button>
            )}
          </>
        )}
        {v.status === "done" && v.application && (
          <button
            type="button"
            className="btn py-1 text-[12.5px]"
            disabled={toNative.isPending || toNative.isSuccess}
            onClick={() => toNative.mutate()}
          >
            {toNative.isSuccess
              ? t("testing.migration.switched")
              : t("testing.migration.switch", { app: v.application.title })}
          </button>
        )}
      </div>
      {confirm && !running && v.status !== "rolled_back" && (
        <p className="m-0 text-[12px] text-muted">{t("testing.migration.rollbackHint")}</p>
      )}
    </li>
  );
}
