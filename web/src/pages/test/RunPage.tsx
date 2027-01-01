// Esecuzione di un caso (/test/runs/$id): i passi uno sotto l'altro, ognuno con azione, dati e
// risultato atteso e quattro pulsanti grandi (superato, fallito, bloccato, non applicabile). Il
// risultato effettivo si scrive sotto il passo; da un passo fallito nasce il bug precompilato.
// Pensata prima per il telefono: un passo registrato porta al successivo.
import { useEffect, useRef, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { Dialog } from "../../components/work-ui";
import { runOutcome, testingApi, type RunStep, type RunView, type StepStatus } from "../../api/testingApi";
import { AttachmentLinks, OutcomeTag, TestNav } from "./ui";
import { StartButton } from "./CyclesPage";
import { Markdown } from "../../components/markdown";
import { stepsToRecheck } from "./context";
import { environmentName } from "../../components/environments";
import { ConfirmStep } from "../../components/ConfirmStep";
import { abortLosses } from "./abortRunModel";

const BUTTONS: { s: Exclude<StepStatus, "no_run">; cls: string }[] = [
  { s: "passed", cls: "border-ok text-ok" },
  { s: "failed", cls: "border-danger text-danger" },
  { s: "blocked", cls: "border-flag text-flag" },
  { s: "na", cls: "border-hair text-muted" },
];

export function RunPage({ id }: { id: string }) {
  const t = useT();
  const qc = useQueryClient();
  const run = useQuery({ queryKey: ["testing", "run", id], queryFn: () => testingApi.run(id) });
  const set = (r: RunView) => qc.setQueryData(["testing", "run", id], r);
  const [focus, setFocus] = useState<number | null>(null);
  const [bugStep, setBugStep] = useState<RunStep | null>(null);
  const d = run.data;
  const check = d?.cycle ? stepsToRecheck(d.cycle.environment, d.steps) : [];
  const done = d ? d.steps.filter((s) => s.status !== "no_run").length : 0;
  return (
    <div>
      <PageHeader path={t("testing.path")} title={d?.case?.title ?? t("testing.run.title")} />
      <div className="flex flex-col gap-4 px-4 pb-8 md:px-7">
        <TestNav active="cicli" />
        {run.isPending && <Loading />}
        <ErrorNote error={run.error} />
        {d && (
          <>
            <RunHeader d={d} done={done} />
            {d.variant && <strong className="break-words bg-sel/40 p-3">{d.variant}</strong>}
            {d.cycle && check.length > 0 && (
              <div
                role="status"
                className="flex max-w-3xl flex-wrap gap-2 border-l-4 border-flag pl-3"
                data-testid="ambiente-passi"
              >
                {t("testing.context.mismatch", { env: environmentName(d.cycle.environment), steps: check.join(", ") })}
                {d.case && (
                  <Link to="/e/$key" params={{ key: d.case.key }} className="text-accent underline">
                    {t("testing.context.review", { key: d.case.key })}
                  </Link>
                )}
              </div>
            )}
            {d.preconditions && (
              <div className="flex max-w-3xl items-baseline gap-2 border-l-4 border-rule pl-3">
                <span className="label">{t("testing.steps.preconditions")}</span>
                <div className="min-w-0 flex-1">
                  <Markdown text={d.preconditions} />
                </div>
              </div>
            )}
            <ol className="m-0 flex max-w-3xl list-none flex-col gap-3 p-0" aria-label={t("testing.steps.title")}>
              {d.steps.map((st) => (
                <StepCard
                  key={st.position}
                  run={d}
                  st={st}
                  focused={focus === st.position}
                  onSaved={(r, next) => {
                    set(r);
                    if (next) setFocus(Math.min(st.position + 1, r.steps.length));
                  }}
                  onBug={() => setBugStep(st)}
                  onChanged={set}
                />
              ))}
            </ol>
            {d.steps.length === 0 && <p className="m-0 text-muted">{t("testing.run.noSteps")}</p>}
            <AttachmentLinks links={d.links} />
            {d.in_progress ? <Finish d={d} onDone={set} /> : <Concluded d={d} />}
          </>
        )}
      </div>
      {bugStep && d && <BugDialog run={d} st={bugStep} onClose={() => setBugStep(null)} onDone={set} />}
    </div>
  );
}

function RunHeader({ d, done }: { d: RunView; done: number }) {
  const t = useT();
  return (
    <section className="flex max-w-3xl flex-col gap-1" aria-label={t("testing.run.where")}>
      <span className="flex flex-wrap items-baseline gap-2">
        {d.case && (
          <Link to="/e/$key" params={{ key: d.case.key }} className="font-mono text-[12px] text-accent">
            {d.case.key}
          </Link>
        )}
        {d.case_version != null && (
          <span className="text-[12px] text-muted">{t("testing.steps.version", { n: d.case_version })}</span>
        )}
        <OutcomeTag outcome={d.in_progress ? runOutcome(d.steps) : d.status} />
      </span>
      {d.cycle && (
        <span className="text-[12.5px] text-muted">
          <Link to="/test/cycles/$id" params={{ id: d.cycle.id }}>
            {d.cycle.name}
          </Link>
          {[
            d.cycle.application,
            d.cycle.version && t("testing.cycle.versionShort", { v: d.cycle.version }),
            d.cycle.environment && environmentName(d.cycle.environment),
            d.cycle.change_number,
          ]
            .filter(Boolean)
            .map((x) => ` · ${x}`)
            .join("")}
        </span>
      )}
      {d.steps.length > 0 && (
        <span className="font-mono text-[12px] tabular" role="status">
          {t("testing.run.progress", { done, total: d.steps.length })}
        </span>
      )}
    </section>
  );
}

function StepCard({
  run,
  st,
  focused,
  onSaved,
  onBug,
  onChanged,
}: {
  run: RunView;
  st: RunStep;
  focused: boolean;
  onSaved: (r: RunView, next: boolean) => void;
  onBug: () => void;
  onChanged: (r: RunView) => void;
}) {
  const t = useT();
  const ref = useRef<HTMLLIElement>(null);
  const [actual, setActual] = useState(st.actual);
  const [open, setOpen] = useState(false);
  useEffect(() => setActual(st.actual), [st.actual]);
  useEffect(() => {
    if (focused) ref.current?.scrollIntoView({ block: "start", behavior: "smooth" });
  }, [focused]);
  const m = useMutation({
    mutationFn: (s: { status?: StepStatus; actual?: string }) => testingApi.recordStep(run.id, st.position, s),
    onSuccess: (r, s) => onSaved(r, !!s.status && s.status !== "failed"),
  });
  const can = run.can.execute;
  const showActual = can
    ? open || st.status === "failed" || st.status === "blocked" || actual !== ""
    : st.actual !== "";
  const border =
    st.status === "passed"
      ? "border-l-ok"
      : st.status === "failed"
        ? "border-l-danger"
        : st.status === "blocked"
          ? "border-l-flag"
          : "border-l-hair";
  return (
    <li
      ref={ref}
      className={`flex scroll-mt-20 flex-col gap-2 border border-hair border-l-4 p-3 ${border}`}
      aria-label={t("testing.steps.n", { n: st.position })}
    >
      <div className="flex items-baseline gap-2">
        <span className="font-mono text-[12px] font-bold">{t("testing.steps.n", { n: st.position })}</span>
        <span className="ml-auto">
          <OutcomeTag outcome={st.status} />
        </span>
      </div>
      <p className="m-0 whitespace-pre-wrap text-[15px]">{st.action}</p>
      {st.data && (
        <p className="m-0 whitespace-pre-wrap font-mono text-[12.5px]">
          <span className="label mr-2 font-sans">{t("testing.steps.data")}</span>
          {st.data}
        </p>
      )}
      {st.expected && (
        <p className="m-0 whitespace-pre-wrap text-muted">
          <span className="label mr-2">{t("testing.steps.expected")}</span>
          <span>{st.expected}</span>
        </p>
      )}
      {can && (
        <div
          className="grid grid-cols-2 gap-2 sm:grid-cols-4"
          role="group"
          aria-label={t("testing.run.stepOutcome", { n: st.position })}
        >
          {BUTTONS.map((b) => (
            <button
              key={b.s}
              type="button"
              className={`btn min-h-[44px] ${b.cls} ${st.status === b.s ? "font-bold bg-sel" : ""}`}
              aria-pressed={st.status === b.s}
              disabled={m.isPending}
              onClick={() => m.mutate({ status: b.s, actual: actual !== st.actual ? actual : undefined })}
            >
              {t(`testing.stepStatus.${b.s}`)}
            </button>
          ))}
        </div>
      )}
      {showActual &&
        (can ? (
          <label className="flex flex-col gap-1">
            <span className="label">{t("testing.run.actual")}</span>
            <textarea
              className="field min-h-[3.5rem]"
              maxLength={20000}
              value={actual}
              onChange={(e) => setActual(e.target.value)}
              onBlur={() => actual !== st.actual && m.mutate({ actual })}
            />
          </label>
        ) : (
          <p className="m-0 whitespace-pre-wrap">
            <span className="label mr-2">{t("testing.run.actual")}</span>
            <span>{st.actual}</span>
          </p>
        ))}
      {can && !showActual && (
        <button type="button" className="self-start text-[12px] text-accent underline" onClick={() => setOpen(true)}>
          {t("testing.run.addActual")}
        </button>
      )}
      <BugLine run={run} st={st} onBug={onBug} onChanged={onChanged} />
      <ErrorNote error={m.error} />
    </li>
  );
}

/**
 * Il bug del passo: quello collegato (con «Stacca» se è sbagliato), oppure «Crea il bug» e «Collega un bug che c'è».
 * Vale anche a esecuzione conclusa (è una registrazione in più, non cambia l'esito): lì si offre sui passi falliti o bloccati.
 */
function BugLine({
  run,
  st,
  onBug,
  onChanged,
}: {
  run: RunView;
  st: RunStep;
  onBug: () => void;
  onChanged: (r: RunView) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [linking, setLinking] = useState(false);
  const [bug, setBug] = useState("");
  const done = (r: RunView) => {
    onChanged(r);
    setLinking(false);
    setBug("");
    void qc.invalidateQueries({ queryKey: ["testing", "cycle"] });
  };
  const link = useMutation({ mutationFn: (b: string) => testingApi.linkBug(run.id, st.position, b), onSuccess: done });
  const unlink = useMutation({ mutationFn: () => testingApi.unlinkBug(run.id, st.position), onSuccess: done });
  const failedStep = st.status === "failed" || (!run.in_progress && st.status === "blocked");
  return (
    <>
      {st.bug && (
        <span className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
          <span>
            {t("testing.run.bug")}{" "}
            <Link to="/e/$key" params={{ key: st.bug.key }} className="font-mono text-accent underline">
              {st.bug.key}
            </Link>{" "}
            {st.bug.title}
          </span>
          {run.can.bug && (
            <button
              type="button"
              className="touch-44 text-muted underline hover:text-danger"
              disabled={unlink.isPending}
              onClick={() => unlink.mutate()}
            >
              {t("testing.run.unlinkBug")}
            </button>
          )}
        </span>
      )}
      {!st.bug && run.can.bug && failedStep && !linking && (
        <div className="flex flex-wrap gap-2">
          <button type="button" className="btn min-h-[44px] text-danger" onClick={onBug}>
            {t("testing.run.createBug")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={() => setLinking(true)}>
            {t("testing.run.linkBug")}
          </button>
        </div>
      )}
      {!st.bug && linking && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (bug) link.mutate(bug);
          }}
        >
          <label className="flex min-w-0 flex-1 basis-56 flex-col gap-1">
            <span className="label">{t("testing.run.linkBugPick")}</span>
            <EntitySelect
              kind="element"
              types={["bug"]}
              className="field"
              aria-label={t("testing.run.linkBugPick")}
              value={bug}
              onChange={setBug}
              noneLabel={t("testing.run.linkBugNone")}
            />
          </label>
          <button className="btn btn-primary min-h-[44px]" disabled={!bug || link.isPending}>
            {t("testing.run.linkBugGo")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={() => setLinking(false)}>
            {t("testing.run.linkBugCancel")}
          </button>
        </form>
      )}
      <ErrorNote error={link.error ?? unlink.error} />
    </>
  );
}

function Finish({ d, onDone }: { d: RunView; onDone: (r: RunView) => void }) {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const [notes, setNotes] = useState("");
  const [status, setStatus] = useState("");
  const computed = runOutcome(d.steps);
  const pending = d.steps.filter((s) => s.status === "no_run").length;
  const finish = useMutation({
    mutationFn: () => testingApi.finishRun(d.id, { status: d.steps.length === 0 ? status : undefined, notes }),
    onSuccess: (r) => {
      onDone(r);
      void qc.invalidateQueries({ queryKey: ["testing"] });
    },
  });
  const abort = useMutation({
    mutationFn: () => testingApi.abortRun(d.id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["testing"] });
      if (d.cycle) void nav({ to: "/test/cycles/$id", params: { id: d.cycle.id } });
      else void nav({ to: "/test/cycles" });
    },
  });
  const losses = abortLosses(d.steps);
  return (
    <section
      className="flex max-w-3xl flex-col gap-3 border-t-2 border-rule pt-3"
      aria-label={t("testing.run.finishTitle")}
    >
      <SectionTitle>{t("testing.run.finishTitle")}</SectionTitle>
      {d.steps.length > 0 ? (
        <p className="m-0">
          {t("testing.run.computed")} <OutcomeTag outcome={computed} />
          {pending > 0 && (
            <span className="ml-2 text-[12.5px] text-flag">{t("testing.run.pending", { count: pending })}</span>
          )}
        </p>
      ) : (
        <label className="flex max-w-xs flex-col gap-1">
          <span className="label">{t("testing.run.outcome")}</span>
          <Select className="field" value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">{t("testing.run.pickOutcome")}</option>
            {(["passed", "failed", "blocked", "na"] as const).map((o) => (
              <option key={o} value={o}>
                {t(`testing.outcome.${o}`)}
              </option>
            ))}
          </Select>
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("testing.run.notes")}</span>
        <textarea
          className="field min-h-[3rem]"
          maxLength={20000}
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
        />
      </label>
      <ErrorNote error={finish.error ?? abort.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary min-h-[44px]"
          disabled={finish.isPending || (d.steps.length === 0 && !status)}
          onClick={() => finish.mutate()}
        >
          {t("testing.run.finish")}
        </button>
        {losses.recorded > 0 && !losses.hasBug ? (
          <ConfirmStep
            danger
            label={t("testing.run.abort")}
            question={t("testing.run.abortQuestion")}
            confirmLabel={t("testing.run.abort")}
            cancelLabel={t("common.leaveAsIs")}
            effects={[t("testing.run.abortLoses", { count: losses.recorded, total: losses.total })]}
            disabled={abort.isPending}
            onConfirm={() => abort.mutate()}
            testId="annulla-esecuzione"
          />
        ) : (
          <button
            type="button"
            className="btn min-h-[44px]"
            disabled={abort.isPending || losses.hasBug}
            onClick={() => abort.mutate()}
          >
            {t("testing.run.abort")}
          </button>
        )}
      </div>
      {losses.hasBug && <p className="m-0 text-[12.5px] text-muted">{t("testing.run.abortHasBug")}</p>}
    </section>
  );
}

function Concluded({ d }: { d: RunView }) {
  const t = useT();
  return (
    <section
      className="flex max-w-3xl flex-col gap-1 border-t-2 border-rule pt-3"
      aria-label={t("testing.run.concluded")}
    >
      <SectionTitle>{t("testing.run.concluded")}</SectionTitle>
      <p className="m-0">
        <OutcomeTag outcome={d.status} />{" "}
        <span className="text-[12.5px] text-muted">
          {[
            d.tester,
            d.executed_at && date(d.executed_at),
            d.duration_seconds != null &&
              t("testing.run.duration", { m: Math.max(1, Math.round(d.duration_seconds / 60)) }),
          ]
            .filter(Boolean)
            .join(" · ")}
        </span>
      </p>
      {d.notes && <Markdown text={d.notes} />}
      {d.origin === "import" && <p className="m-0 text-[12px] text-muted">{t("testing.run.imported")}</p>}
      {d.origin === "native" && (
        <p className="m-0 max-w-prose text-[12.5px] text-muted" data-testid="esecuzione-non-modificabile">
          {t("testing.run.lockedNote")}{" "}
          {d.cycle ? (
            <Link to="/test/cycles/$id" params={{ id: d.cycle.id }} className="text-accent underline">
              {t("testing.run.lockedFix")}
            </Link>
          ) : (
            t("testing.run.lockedFix")
          )}
          {d.can.bug && <> {t("testing.run.lockedBugs")}</>}
        </p>
      )}
      {d.cycle && <AfterRun d={d} cycleId={d.cycle.id} />}
    </section>
  );
}

/**
 * Dopo «Concludi»: il prossimo caso del ciclo ancora da eseguire e il ritorno al ciclo, invece di una
 * pagina che finisce lì.
 */
function AfterRun({ d, cycleId }: { d: RunView; cycleId: string }) {
  const t = useT();
  const c = useQuery({ queryKey: ["testing", "cycle", cycleId], queryFn: () => testingApi.cycle(cycleId) });
  const items = c.data?.items ?? [];
  const here = items.findIndex((it) => it.id === d.item_id);
  const todo = (it: (typeof items)[number]) =>
    !!it.case_id &&
    it.id !== d.item_id &&
    (it.status === "no_run" || it.status === "not_completed" || !!it.open_run_id);
  const next = items.slice(here + 1).find(todo) ?? items.slice(0, Math.max(here, 0)).find(todo);
  return (
    <div className="mt-2 flex flex-wrap items-center gap-3" data-testid="dopo-esecuzione">
      {c.data?.can.execute && c.data.status === "open" && next && (
        <span className="flex flex-wrap items-center gap-2">
          <span className="text-[13px]">
            {t("testing.run.nextCase")} <span className="font-mono">{next.case_key}</span> {next.case_title}{" "}
            {next.variant}
          </span>
          <StartButton itemId={next.id} resume={!!next.open_run_id} small={false} />
        </span>
      )}
      {c.data && !next && <span className="text-[13px] text-muted">{t("testing.run.noNextCase")}</span>}
      <Link to="/test/cycles/$id" params={{ id: cycleId }} className="btn min-h-[44px] no-underline">
        {t("testing.run.backToCycle")}
      </Link>
    </div>
  );
}

function BugDialog({
  run,
  st,
  onClose,
  onDone,
}: {
  run: RunView;
  st: RunStep;
  onClose: () => void;
  onDone: (r: RunView) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [space, setSpace] = useState(run.bug_spaces[0] ?? "");
  const [priority, setPriority] = useState(
    run.bug_priorities.find((p) => /alta|high/i.test(p)) ?? run.bug_priorities[0] ?? "",
  );
  const [title, setTitle] = useState("");
  const [notes, setNotes] = useState("");
  const m = useMutation({
    mutationFn: () =>
      testingApi.bugFromStep(run.id, st.position, {
        space,
        priority: priority || undefined,
        title: title.trim() || undefined,
        notes: notes.trim() || undefined,
      }),
    onSuccess: (r) => {
      onDone(r);
      void qc.invalidateQueries({ queryKey: ["testing", "cycle"] });
      onClose();
    },
  });
  return (
    <Dialog title={t("testing.bugDialog.title", { n: st.position })} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">{t("testing.bugDialog.intro")}</p>
        {run.bug_spaces.length === 0 ? (
          <p className="m-0 text-flag">{t("testing.bugDialog.noSpace")}</p>
        ) : (
          <label className="flex flex-col gap-1">
            <span className="label">{t("testing.plan.space")}</span>
            <Select className="field" value={space} onChange={(e) => setSpace(e.target.value)}>
              {run.bug_spaces.map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.bugDialog.titleField")}</span>
          <input
            className="field"
            maxLength={500}
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder={t("testing.bugDialog.titleHint", { case: run.case?.title ?? "", n: st.position })}
          />
        </label>
        {run.bug_priorities.length > 0 && (
          <label className="flex flex-col gap-1">
            <span className="label">{t("testing.bugDialog.priority")}</span>
            <Select className="field" value={priority} onChange={(e) => setPriority(e.target.value)}>
              {run.bug_priorities.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.bugDialog.notes")}</span>
          <textarea className="field min-h-[3rem]" value={notes} onChange={(e) => setNotes(e.target.value)} />
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary min-h-[44px]" disabled={m.isPending || !space}>
            {t("testing.bugDialog.create")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={onClose}>
            {t("testing.common.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
