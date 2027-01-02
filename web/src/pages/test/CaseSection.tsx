// Sezione «Passi» nella pagina di un caso di test: precondizioni, passi (azione, risultato atteso,
// dati) con le versioni e gli elementi verificati. Cartella, tipo, applicazione e responsabile
// stanno nella colonna laterale (CaseFactsSide). Titolo, descrizione, fase e commenti sono quelli di ogni elemento.
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { cleanSteps, folderPathOf, testingApi, type CaseUpdate, type CaseView, type Step } from "../../api/testingApi";
import { AttachmentLinks, KindTag, OutcomeTag } from "./ui";
import { Markdown } from "../../components/markdown";
import { environmentName } from "../../components/environments";
import { useHistoryPage } from "../../components/HistoryPages";

const EMPTY: Step = { action: "", expected: "", data: "" };

export function CaseSection({ refKey }: { refKey: string }) {
  const t = useT();
  const c = useQuery({ queryKey: ["testing", "case", refKey], queryFn: () => testingApi.getCase(refKey) });
  if (c.isPending) return <Loading />;
  if (c.error) return <ErrorNote error={c.error} />;
  const v = c.data;
  return (
    <div className="flex flex-col gap-5">
      <StepsEditor v={v} />
      <Verifies v={v} />
      <AttachmentLinks links={v.links} />
      <CaseRuns v={v} />
      <Versions v={v} />
      {v.imported && <p className="m-0 text-[12px] text-muted">{t("testing.case.importedNote")}</p>}
    </div>
  );
}

/**
 * I dati del caso nella colonna laterale («Dati del caso»): cartella, tipo, applicazione, identificativo
 * dell'automatico, responsabile e ultimo esito. Chi può scrivere li cambia uno per uno, dove li legge.
 */
export function CaseFactsSide({ refKey }: { refKey: string }) {
  const c = useQuery({ queryKey: ["testing", "case", refKey], queryFn: () => testingApi.getCase(refKey) });
  if (c.isPending) return <Loading rows={3} />;
  if (c.error) return <ErrorNote error={c.error} />;
  return <CaseFacts v={c.data} />;
}

type FactKey = "folder" | "kind" | "auto" | "app" | "who";

function CaseFacts({ v }: { v: CaseView }) {
  const t = useT();
  const qc = useQueryClient();
  const [editing, setEditing] = useState<FactKey | null>(null);
  const plan = useQuery({
    queryKey: ["testing", "plan", v.space_key, "folders"],
    queryFn: () => testingApi.plan({ space: v.space_key, limit: 1 }),
    enabled: editing === "folder",
  });
  const byId = useMemo(() => new Map((plan.data?.folders ?? []).map((f) => [f.id, f])), [plan.data]);
  const [auto, setAuto] = useState(v.automation_key);
  const m = useMutation({
    mutationFn: (u: CaseUpdate) => testingApi.updateCase(v.key, u),
    onSuccess: (r) => {
      qc.setQueryData(["testing", "case", v.key], r);
      void qc.invalidateQueries({ queryKey: ["testing", "plan"] });
      void qc.invalidateQueries({ queryKey: ["element", v.key] });
      void qc.invalidateQueries({ queryKey: ["activity"] });
      setEditing(null);
    },
  });
  const open = (k: FactKey) => {
    m.reset();
    setAuto(v.automation_key);
    setEditing(k);
  };
  const row = (k: FactKey, label: string, shown: ReactNode, editor: ReactNode) => (
    <div key={k} className="contents" data-dato={k}>
      <dt className="border-b border-hair py-1.5 text-muted">{label}</dt>
      <dd className="m-0 flex min-w-0 flex-col gap-1.5 border-b border-hair py-1.5">
        {editing === k ? (
          <>
            {editor}
            <ErrorNote error={m.error} />
            <button type="button" className="btn self-start px-2 py-0.5 text-[12.5px]" onClick={() => setEditing(null)}>
              {t("testing.common.cancel")}
            </button>
          </>
        ) : (
          <span className="flex min-w-0 items-baseline justify-between gap-2">
            <span className="min-w-0 break-words">{shown}</span>
            {v.can.edit && (
              <button
                type="button"
                className="shrink-0 text-[12px] text-accent underline"
                aria-label={t("testing.case.editOne", { what: label })}
                disabled={m.isPending}
                onClick={() => open(k)}
              >
                {t("testing.common.edit")}
              </button>
            )}
          </span>
        )}
      </dd>
    </div>
  );
  return (
    <dl
      className="m-0 grid grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]"
      aria-label={t("testing.case.facts")}
      data-testid="dati-del-caso"
    >
      {row(
        "folder",
        t("testing.case.folder"),
        v.folder_path || t("testing.folder.none"),
        <Select
          className="field py-1"
          aria-label={t("testing.case.folder")}
          value={v.folder_id ?? ""}
          onChange={(e) => m.mutate({ folder_id: e.target.value })}
        >
          <option value="">{t("testing.folder.none")}</option>
          {(plan.data?.folders ?? []).map((f) => (
            <option key={f.id} value={f.id}>
              {folderPathOf(f.id, byId)}
            </option>
          ))}
        </Select>,
      )}
      {row(
        "kind",
        t("testing.case.kind"),
        <KindTag kind={v.kind} />,
        <Select
          className="field py-1"
          aria-label={t("testing.case.kind")}
          value={v.kind}
          onChange={(e) => m.mutate({ kind: e.target.value as CaseView["kind"] })}
        >
          <option value="manual">{t("testing.kind.manual")}</option>
          <option value="automated">{t("testing.kind.automated")}</option>
        </Select>,
      )}
      {(v.kind === "automated" || v.automation_key) &&
        row(
          "auto",
          t("testing.case.automationKey"),
          <span className="break-all font-mono text-[12px]">{v.automation_key || "—"}</span>,
          <form
            className="flex flex-col gap-1.5"
            onSubmit={(e) => {
              e.preventDefault();
              m.mutate({ automation_key: auto });
            }}
          >
            <input
              className="field py-1 font-mono"
              maxLength={500}
              aria-label={t("testing.case.automationKey")}
              value={auto}
              onChange={(e) => setAuto(e.target.value)}
              placeholder={t("testing.case.automationExample")}
            />
            <span className="text-[12px] text-muted">{t("testing.case.automationHint")}</span>
            <button className="btn btn-primary self-start px-2 py-0.5 text-[12.5px]" disabled={m.isPending}>
              {t("testing.common.save")}
            </button>
          </form>,
        )}
      {row(
        "app",
        t("testing.case.application"),
        v.application ? (
          <Link to="/e/$key" params={{ key: v.application.key }} className="text-fg">
            {v.application.title}
          </Link>
        ) : (
          t("testing.case.noApplication")
        ),
        <EntitySelect
          kind="application"
          className="field py-1"
          aria-label={t("testing.case.application")}
          noneLabel={t("testing.case.noApplication")}
          hints={v.application ? { [v.application.id]: v.application.title } : undefined}
          value={v.application?.id ?? ""}
          onChange={(x) => m.mutate({ application: x })}
        />,
      )}
      {row(
        "who",
        t("roles.assignee"),
        v.assignee?.name ?? <span className="text-muted">{t("roles.nobody")}</span>,
        <EntitySelect
          kind="member"
          className="field py-1"
          aria-label={t("roles.assignee")}
          noneLabel={t("roles.nobody")}
          value={v.assignee?.id ?? ""}
          onChange={(x) => m.mutate({ assignee: x })}
        />,
      )}
      <dt className="py-1.5 text-muted">{t("testing.case.lastOutcome")}</dt>
      <dd className="m-0 flex items-baseline gap-2 py-1.5">
        <OutcomeTag outcome={v.last_outcome} />
        {v.last_run_at && <span className="text-[12px] text-muted">{date(v.last_run_at)}</span>}
      </dd>
    </dl>
  );
}

function StepsEditor({ v }: { v: CaseView }) {
  const t = useT();
  const qc = useQueryClient();
  const [pre, setPre] = useState(v.preconditions);
  const [steps, setSteps] = useState<Step[]>(v.step_list.length ? v.step_list : [EMPTY]);
  const [base, setBase] = useState(v.steps_version);
  // Dopo un salvataggio (o un caricamento nuovo) si riparte dai dati del server.
  useEffect(() => {
    setPre(v.preconditions);
    setSteps(v.step_list.length ? v.step_list : [EMPTY]);
    setBase(v.steps_version);
  }, [v.steps_version, v.preconditions, v.step_list]);
  const dirty = pre.trim() !== v.preconditions || JSON.stringify(cleanSteps(steps)) !== JSON.stringify(v.step_list);
  const m = useMutation({
    mutationFn: () =>
      testingApi.updateCase(v.key, { preconditions: pre, steps: cleanSteps(steps), steps_version: base }),
    onSuccess: (r) => {
      qc.setQueryData(["testing", "case", v.key], r);
      void qc.invalidateQueries({ queryKey: ["testing", "versions", v.key] });
      void qc.invalidateQueries({ queryKey: ["testing", "plan"] });
    },
  });
  const set = (i: number, patch: Partial<Step>) => setSteps((s) => s.map((x, j) => (j === i ? { ...x, ...patch } : x)));
  const move = (i: number, d: number) =>
    setSteps((s) => {
      const j = i + d;
      if (j < 0 || j >= s.length) return s;
      const n = [...s];
      [n[i], n[j]] = [n[j], n[i]];
      return n;
    });
  if (!v.can.edit)
    return (
      <section className="flex flex-col gap-2" aria-label={t("testing.steps.title")}>
        <SectionTitle
          aside={<span className="text-[12px] text-muted">{t("testing.steps.version", { n: v.steps_version })}</span>}
        >
          {t("testing.steps.title")}
        </SectionTitle>
        {v.preconditions && (
          <div className="flex items-baseline gap-2">
            <span className="label">{t("testing.steps.preconditions")}</span>
            <div className="min-w-0 flex-1">
              <Markdown text={v.preconditions} />
            </div>
          </div>
        )}
        <StepList steps={v.step_list} />
      </section>
    );
  return (
    <form
      className="flex flex-col gap-3"
      aria-label={t("testing.steps.title")}
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate();
      }}
    >
      <SectionTitle
        aside={<span className="text-[12px] text-muted">{t("testing.steps.version", { n: v.steps_version })}</span>}
      >
        {t("testing.steps.title")}
      </SectionTitle>
      <label className="flex flex-col gap-1">
        <span className="label">{t("testing.steps.preconditions")}</span>
        <textarea
          className="field min-h-[3.5rem]"
          maxLength={20000}
          value={pre}
          onChange={(e) => setPre(e.target.value)}
        />
      </label>
      <ol className="m-0 flex list-none flex-col gap-3 p-0">
        {steps.map((s, i) => (
          <li key={i} className="flex flex-col gap-2 border-l-2 border-hair pl-3">
            <div className="flex items-baseline gap-2">
              <span className="font-mono text-[12px] font-bold">{t("testing.steps.n", { n: i + 1 })}</span>
              <span className="ml-auto flex gap-1">
                <button
                  type="button"
                  className="btn px-2 py-0.5 text-[12px]"
                  aria-label={t("testing.steps.up", { n: i + 1 })}
                  disabled={i === 0}
                  onClick={() => move(i, -1)}
                >
                  ↑
                </button>
                <button
                  type="button"
                  className="btn px-2 py-0.5 text-[12px]"
                  aria-label={t("testing.steps.down", { n: i + 1 })}
                  disabled={i === steps.length - 1}
                  onClick={() => move(i, 1)}
                >
                  ↓
                </button>
                <button
                  type="button"
                  className="btn px-2 py-0.5 text-[12px]"
                  aria-label={t("testing.steps.remove", { n: i + 1 })}
                  onClick={() => setSteps((x) => (x.length > 1 ? x.filter((_, j) => j !== i) : [EMPTY]))}
                >
                  ×
                </button>
              </span>
            </div>
            <div className="grid gap-2 md:grid-cols-3">
              <label className="flex flex-col gap-1">
                <span className="label">{t("testing.steps.action")}</span>
                <textarea
                  className="field min-h-[3rem]"
                  value={s.action}
                  onChange={(e) => set(i, { action: e.target.value })}
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{t("testing.steps.expected")}</span>
                <textarea
                  className="field min-h-[3rem]"
                  value={s.expected}
                  onChange={(e) => set(i, { expected: e.target.value })}
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{t("testing.steps.data")}</span>
                <textarea
                  className="field min-h-[3rem]"
                  value={s.data}
                  onChange={(e) => set(i, { data: e.target.value })}
                />
              </label>
            </div>
          </li>
        ))}
      </ol>
      <ErrorNote error={m.error} />
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className="btn"
          disabled={steps.length >= 200}
          onClick={() => setSteps((s) => [...s, EMPTY])}
        >
          {t("testing.steps.add")}
        </button>
        <button className="btn btn-primary" disabled={!dirty || m.isPending}>
          {t("testing.steps.save")}
        </button>
        {dirty && <span className="text-[12px] text-flag">{t("testing.steps.unsaved")}</span>}
      </div>
    </form>
  );
}

/** Passi in sola lettura. */
export function StepList({ steps }: { steps: Step[] }) {
  const t = useT();
  if (steps.length === 0) return <p className="m-0 text-muted">{t("testing.steps.none")}</p>;
  return (
    <ol className="m-0 flex list-none flex-col p-0">
      {steps.map((s, i) => (
        <li key={i} className="grid gap-x-3 gap-y-1 border-b border-hair py-2 md:grid-cols-[2.5rem_1fr_1fr_12rem]">
          <span className="font-mono text-[12px] font-bold">{i + 1}</span>
          <span className="whitespace-pre-wrap">{s.action}</span>
          <span className="whitespace-pre-wrap text-muted">
            <span className="label mr-1 md:hidden">{t("testing.steps.expected")}</span>
            {s.expected}
          </span>
          <span className="whitespace-pre-wrap font-mono text-[12px]">{s.data}</span>
        </li>
      ))}
    </ol>
  );
}

function Verifies({ v }: { v: CaseView }) {
  const t = useT();
  const qc = useQueryClient();
  const [target, setTarget] = useState("");
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["testing", "case", v.key] });
    void qc.invalidateQueries({ queryKey: ["testing", "coverage"] });
  };
  const add = useMutation({
    mutationFn: () => testingApi.link(v.key, target),
    onSuccess: () => {
      setTarget("");
      refresh();
    },
  });
  const del = useMutation({ mutationFn: (key: string) => testingApi.unlink(v.key, key), onSuccess: refresh });
  return (
    <section className="flex flex-col gap-2" aria-label={t("testing.verifies.title")}>
      <SectionTitle>{t("testing.verifies.title")}</SectionTitle>
      {v.verifies.length === 0 && <p className="m-0 text-muted">{t("testing.verifies.none")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {v.verifies.map((c) => (
          <li key={c.id} className="flex flex-wrap items-baseline gap-2 border-b border-hair py-1.5">
            <Link
              to="/e/$key"
              params={{ key: c.key }}
              className="font-mono text-[12px] text-accent no-underline hover:underline"
            >
              {c.key}
            </Link>
            <span className="min-w-0 flex-1 break-words">{c.title}</span>
            <span className="text-[12px] text-muted">
              {c.type_name} · {c.state}
            </span>
            {v.can.edit && (
              <button
                type="button"
                className="text-[12px] text-muted underline hover:text-danger"
                onClick={() => del.mutate(c.key)}
              >
                {t("testing.verifies.remove")}
              </button>
            )}
          </li>
        ))}
      </ul>
      {v.can.edit && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (target) add.mutate();
          }}
        >
          <label className="flex min-w-[14rem] flex-1 flex-col gap-1">
            <span className="label">{t("testing.verifies.add")}</span>
            <EntitySelect
              kind="element"
              types={["story", "epic", "bug", "requirement"]}
              className="field"
              value={target}
              onChange={(x) => setTarget(x)}
            />
          </label>
          <button className="btn" disabled={!target || add.isPending}>
            {t("testing.verifies.link")}
          </button>
        </form>
      )}
      <ErrorNote error={add.error ?? del.error} />
    </section>
  );
}

function Versions({ v }: { v: CaseView }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const vs = useQuery({
    queryKey: ["testing", "versions", v.key],
    queryFn: () => testingApi.versions(v.key),
    enabled: open,
  });
  const [shown, setShown] = useState<number | null>(null);
  if (v.steps_version <= 1 && !open) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("testing.versions.title")}>
      <button
        type="button"
        className="self-start text-[12.5px] text-accent underline"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        {open ? t("testing.versions.hide") : t("testing.versions.show", { count: v.steps_version })}
      </button>
      {open && vs.isPending && <Loading />}
      <ErrorNote error={vs.error} />
      {open && (
        <ul className="m-0 flex list-none flex-col p-0">
          {(vs.data?.items ?? []).map((x) => (
            <li key={x.version} className="flex flex-col gap-1 border-b border-hair py-1.5">
              <button
                type="button"
                className="flex items-baseline gap-2 text-left hover:text-accent"
                aria-expanded={shown === x.version}
                onClick={() => setShown(shown === x.version ? null : x.version)}
              >
                <span className="font-mono text-[12px] font-bold">v{x.version}</span>
                <span className="text-[12px] text-muted">
                  {date(x.created_at)} · {x.created_by || "—"} · {t("testing.plan.steps", { count: x.steps.length })}
                </span>
              </button>
              {shown === x.version && <StepList steps={x.steps} />}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** Storia delle esecuzioni del caso, in tutti i cicli (nativi e importati da ALM). */
function CaseRuns({ v }: { v: CaseView }) {
  const t = useT();
  const pages = useHistoryPage(v.key);
  const runs = useQuery({
    queryKey: ["testing", "case-runs", v.key, pages.params],
    queryFn: () => testingApi.caseRuns(v.key, pages.params),
    placeholderData: (prev, query) => (query?.queryKey[2] === v.key ? prev : undefined),
  });
  const items = runs.data?.items ?? [];
  const total = runs.data?.total ?? 0;
  if (runs.isPending || total === 0) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("testing.caseRuns.title")}>
      <SectionTitle aside={<span className="text-[12px] text-muted tabular">{total}</span>}>
        {t("testing.caseRuns.title")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((r) => (
          <li
            key={r.id}
            className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-1.5 text-[13px]"
          >
            <OutcomeTag outcome={r.in_progress ? "not_completed" : r.status} />
            <Link to="/test/runs/$id" params={{ id: r.id }} className="text-fg">
              {r.executed_at ? date(r.executed_at) : t("testing.caseRuns.inProgress")}
            </Link>
            <span className="min-w-0 flex-1 break-words text-muted">
              {[
                r.cycle,
                r.variant,
                r.version && t("testing.cycle.versionShort", { v: r.version }),
                r.environment && environmentName(r.environment),
                r.tester,
              ]
                .filter(Boolean)
                .join(" · ")}
            </span>
            {r.origin === "import" && <span className="text-[11px] text-muted">{t("testing.origin.import")}</span>}
          </li>
        ))}
      </ul>
      {pages.controls(total, runs.isFetching)}
      <ErrorNote error={runs.error} />
    </section>
  );
}
