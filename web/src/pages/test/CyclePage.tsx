// Un ciclo di test (/test/cycles/$id): dati del ciclo, numeri, casi pianificati con chi li esegue e
// l'ultimo esito, difetti trovati. Da qui si pianificano i casi (una cartella intera o uno per
// uno), si assegnano, si eseguono e si chiude il ciclo.
import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { Dialog } from "../../components/work-ui";
import { executedPct, folderPathOf, testingApi, type CycleView } from "../../api/testingApi";
import { CountsBar, KindTag, OutcomeTag, TestNav } from "./ui";
import { CycleDialog, StartButton } from "./CyclesPage";
import { AcceptancePlan } from "../programs/AcceptancePlan";
import { AcceptanceBlock, kindName } from "./Acceptance";
import { ImportedCycleDialog } from "./ImportedCycleDialog";
import { missingLinks } from "./context";
import { RegressionProposals } from "./RegressionProposals";
import { Markdown } from "../../components/markdown";
import { environmentName } from "../../components/environments";

export function CyclePage({ id }: { id: string }) {
  const t = useT();
  const qc = useQueryClient();
  const c = useQuery({ queryKey: ["testing", "cycle", id], queryFn: () => testingApi.cycle(id) });
  const [editing, setEditing] = useState(false);
  const [planning, setPlanning] = useState(false);
  const [filter, setFilter] = useState("");
  const close = useMutation({
    mutationFn: (status: "open" | "closed") => testingApi.updateCycle(id, { status }),
    onSuccess: (r) => {
      qc.setQueryData(["testing", "cycle", id], r);
      void qc.invalidateQueries({ queryKey: ["testing", "cycles"] });
    },
  });
  const d = c.data;
  const signing = d?.acceptance_status === "requested" || d?.acceptance_status === "signed";
  const canEdit = (d?.can.edit && d.status === "open") || (d?.can.classify && !signing);
  const missing = d?.origin === "native" ? missingLinks(d) : [];
  const items = (d?.items ?? []).filter((it) => !filter || it.status === filter);
  return (
    <div>
      <PageHeader
        path={t("testing.path")}
        title={d?.name ?? t("testing.cycles.title")}
        actions={
          d?.can.edit ? (
            <>
              <button type="button" className="btn" onClick={() => setEditing(true)}>
                {t("testing.common.edit")}
              </button>
              {d.status === "open" ? (
                <button type="button" className="btn" disabled={close.isPending} onClick={() => close.mutate("closed")}>
                  {t("testing.cycle.close")}
                </button>
              ) : (
                <button type="button" className="btn" disabled={close.isPending} onClick={() => close.mutate("open")}>
                  {t("testing.cycle.reopen")}
                </button>
              )}
            </>
          ) : d?.can.classify && !signing ? (
            <button type="button" className="btn" onClick={() => setEditing(true)}>
              {t("test.imported.classify")}
            </button>
          ) : undefined
        }
      />
      <div className="@container/ciclo flex min-w-0 flex-col gap-5 px-4 pb-8 md:px-7">
        <TestNav active="cicli" />
        {c.isPending && <Loading />}
        <ErrorNote error={c.error ?? close.error} />
        {d && (
          <>
            <CycleFacts d={d} />
            {missing.length > 0 && (
              <div
                className="flex max-w-3xl flex-col items-start gap-1 border-l-2 border-rule pl-3 text-[13px]"
                data-testid="ciclo-contesto"
              >
                <strong>
                  {t("testing.context.missing", {
                    list: missing
                      .map((k) =>
                        t(
                          k === "kind"
                            ? "test.kind.label"
                            : k === "project"
                              ? "test.project.label"
                              : "testing.cycle.change",
                        ),
                      )
                      .join(" · "),
                  })}
                </strong>
                {!d.change_number && <span>{t("testing.context.standalone")}</span>}
                {(missing.includes("kind") || missing.includes("project")) && (
                  <span>{t("testing.context.project")}</span>
                )}
                {d.can.edit && d.status === "open" && (
                  <button className="touch-44 text-accent underline" onClick={() => setEditing(true)}>
                    {t("testing.context.edit")}
                  </button>
                )}
              </div>
            )}
            <AccessNote d={d} />
            <section className="flex flex-col gap-2" aria-label={t("testing.cycle.items")}>
              <SectionTitle
                aside={
                  d.can.edit && d.status === "open" ? (
                    <button
                      type="button"
                      className="text-[12px] text-accent underline"
                      onClick={() => setPlanning(true)}
                    >
                      {t("testing.cycle.plan")}
                    </button>
                  ) : undefined
                }
              >
                {t("testing.cycle.items")}
              </SectionTitle>
              {d.items.length > 0 && (
                <label className="flex max-w-xs flex-col gap-1">
                  <span className="label">{t("testing.cycle.filter")}</span>
                  <Select className="field" value={filter} onChange={(e) => setFilter(e.target.value)}>
                    <option value="">{t("testing.cycles.all")}</option>
                    {(["no_run", "not_completed", "failed", "blocked", "passed", "na"] as const).map((o) => (
                      <option key={o} value={o}>
                        {t(`testing.outcome.${o}`)}
                      </option>
                    ))}
                  </Select>
                </label>
              )}
              {items.length === 0 && (
                <p className="m-0 text-muted">
                  {t(d.items.length === 0 ? "testing.cycle.noItems" : "testing.cycle.none_with_outcome")}
                </p>
              )}
              <ul className="m-0 flex list-none flex-col p-0">
                {items.map((it) => (
                  <li
                    key={it.id}
                    className="grid gap-x-3 gap-y-1 border-b border-hair py-2 md:grid-cols-[minmax(0,1fr)_auto]"
                  >
                    <span className="flex min-w-0 flex-col">
                      <span className="flex flex-wrap items-baseline gap-2">
                        {it.case_id ? (
                          <Link
                            to="/e/$key"
                            params={{ key: it.case_key }}
                            className="font-mono text-[12px] text-accent no-underline hover:underline"
                          >
                            {it.case_key}
                          </Link>
                        ) : (
                          <span className="font-mono text-[12px] text-muted">{it.case_key}</span>
                        )}
                        <span className="min-w-0 break-words">{it.case_title}</span>
                        {it.variant && <strong className="break-words text-accent">{it.variant}</strong>}
                      </span>
                      <span className="flex flex-wrap items-baseline gap-2 text-[12px] text-muted">
                        {it.folder_path && <span>{it.folder_path}</span>}
                        <KindTag kind={it.kind} />
                        <span>{t("testing.plan.steps", { count: it.steps })}</span>
                        {it.last_run_at && <span>{date(it.last_run_at)}</span>}
                        {it.defects > 0 && (
                          <span className="text-danger">{t("testing.cycle.itemDefects", { count: it.defects })}</span>
                        )}
                      </span>
                    </span>
                    <span className="flex flex-wrap items-center gap-2">
                      <OutcomeTag outcome={it.status} />
                      {d.can.edit && d.status === "open" ? (
                        <AssigneeSelect itemId={it.id} cycleId={d.id} value={it.assignee_id} name={it.assignee} />
                      ) : (
                        it.assignee && <span className="text-[12px] text-muted">{it.assignee}</span>
                      )}
                      {d.can.execute && it.case_id && <StartButton itemId={it.id} resume={!!it.open_run_id} />}
                      {it.last_run_id && !it.open_run_id && (
                        <Link to="/test/runs/$id" params={{ id: it.last_run_id }} className="text-[12px] text-accent">
                          {t("testing.cycle.lastRun")}
                        </Link>
                      )}
                      {/* un caso messo per errore si toglie finché non ha esecuzioni. */}
                      {d.can.edit && d.status === "open" && !it.last_run_id && !it.open_run_id && (
                        <RemoveItem itemId={it.id} cycleId={d.id} name={`${it.case_key} ${it.case_title}`} />
                      )}
                    </span>
                  </li>
                ))}
              </ul>
            </section>
            {d.kind === "acceptance" && d.origin === "native" && d.can.edit && d.project && (
              <AcceptancePlan cycle={d.id} />
            )}
            <AcceptanceBlock d={d} onEdit={canEdit ? () => setEditing(true) : undefined} />
            {d.can.edit && d.status === "open" && <RegressionProposals cycle={d} />}
            <Defects d={d} />
          </>
        )}
      </div>
      {editing && d && d.can.edit && <CycleDialog cycle={d} onClose={() => setEditing(false)} />}
      {editing && d && d.can.classify && <ImportedCycleDialog cycle={d} onClose={() => setEditing(false)} />}
      {planning && d && <PlanDialog cycle={d} onClose={() => setPlanning(false)} />}
    </div>
  );
}

/** Per chi apre il ciclo senza azioni: quale ruolo serve per eseguire o modificare e chi lo concede
 *  (gli amministratori, come il riquadro di sola lettura degli sprint). */
function AccessNote({ d }: { d: CycleView }) {
  const t = useT();
  if (d.origin !== "native") return null; // i cicli importati non si eseguono né si modificano qui
  // Un ciclo chiuso non si esegue per nessuno: lì manca solo, eventualmente, il permesso di modifica.
  const noRun = d.status === "open" && !d.can.execute;
  const noEdit = !d.can.edit;
  if (!noRun && !noEdit) return null;
  const both = noRun && noEdit;
  const who = (d.access_from ?? []).join(", ");
  const what = both
    ? t("testing.cycle.access.both")
    : noRun
      ? t("testing.cycle.access.execute")
      : t("testing.cycle.access.edit");
  const from = who
    ? t(both ? "testing.cycle.access.fromBoth" : "testing.cycle.access.from", { who })
    : t(both ? "testing.cycle.access.fromNobodyBoth" : "testing.cycle.access.fromNobody");
  return (
    <p
      role="note"
      className="m-0 border-l-[3px] border-muted bg-sel/40 px-3 py-2 text-[12.5px]"
      data-testid="ciclo-ruoli"
    >
      {what} {from}
    </p>
  );
}

function CycleFacts({ d }: { d: CycleView }) {
  const t = useT();
  const rows: [string, React.ReactNode][] = [
    [
      t("testing.case.application"),
      d.application && (
        <Link to="/e/$key" params={{ key: d.application.key }}>
          {d.application.title}
        </Link>
      ),
    ],
    [t("test.kind.label"), kindName(t, d.kind)],
    [
      t("test.project.label"),
      d.project && (
        <Link to="/e/$key" params={{ key: d.project.key }}>
          {d.project.key} {d.project.title}
        </Link>
      ),
    ],
    [t("testing.cycle.version"), d.version],
    [t("testing.cycle.environment"), d.environment && environmentName(d.environment)],
    [
      t("testing.cycle.change"),
      d.change_number && (
        <Link to="/change/$number/certification" params={{ number: d.change_number }}>
          {d.change_number}
        </Link>
      ),
    ],
    [t("testing.cycle.period"), (d.starts_on || d.ends_on) && `${date(d.starts_on)} → ${date(d.ends_on)}`],
    [
      t("testing.cycle.state"),
      d.origin === "import"
        ? t("testing.origin.import")
        : d.status === "open"
          ? t("testing.cycles.openTag")
          : t("testing.cycles.closedTag"),
    ],
  ];
  return (
    <section
      className="grid grid-cols-1 gap-4 @min-[42rem]/ciclo:grid-cols-[minmax(0,1fr)_18rem]"
      aria-label={t("testing.cycle.facts")}
    >
      <dl className="m-0 grid grid-cols-[min(9rem,39%)_minmax(0,1fr)] gap-x-3 gap-y-1 text-[13px]">
        {rows
          .filter(([, v]) => !!v)
          .map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-muted">{k}</dt>
              <dd className="m-0 break-words">{v}</dd>
            </div>
          ))}
        {d.description && (
          <>
            <dt className="text-muted">{t("testing.cycle.description")}</dt>
            <dd className="m-0">
              <Markdown text={d.description} />
            </dd>
          </>
        )}
      </dl>
      <div className="flex flex-col gap-2 border border-rule p-3">
        <span className="label">{t("testing.cycle.progress")}</span>
        <span className="font-mono text-[28px] font-bold tabular leading-none">
          {executedPct(d.counts) === null ? t("testing.qa.noCases") : executedPct(d.counts) + "%"}
        </span>
        <span className="text-[12px] text-muted">{t("testing.cycle.executedHint")}</span>
        <CountsBar c={d.counts} />
      </div>
    </section>
  );
}

/** «Togli dal ciclo» con conferma: il caso torna solo nel catalogo, nessuna esecuzione si perde. */
function RemoveItem({ itemId, cycleId, name }: { itemId: string; cycleId: string; name: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [asking, setAsking] = useState(false);
  const m = useMutation({
    mutationFn: () => testingApi.removeItem(itemId),
    onSuccess: () => {
      setAsking(false);
      void qc.invalidateQueries({ queryKey: ["testing", "cycle", cycleId] });
      void qc.invalidateQueries({ queryKey: ["testing", "cycles"] });
    },
  });
  if (!asking)
    return (
      <button type="button" className="text-[12px] text-accent underline" onClick={() => setAsking(true)}>
        {t("testing.cycle.remove")}
      </button>
    );
  return (
    <span
      role="group"
      aria-label={t("testing.cycle.removeAsk", { name })}
      className="flex flex-wrap items-center gap-2 text-[12px]"
    >
      <span>{t("testing.cycle.removeAsk", { name })}</span>
      <button
        type="button"
        className="btn btn-danger py-0.5 text-[12px]"
        disabled={m.isPending}
        onClick={() => m.mutate()}
      >
        {t("testing.cycle.removeConfirm")}
      </button>
      <button type="button" className="btn py-0.5 text-[12px]" onClick={() => setAsking(false)}>
        {t("testing.common.cancel")}
      </button>
      <ErrorNote error={m.error} />
    </span>
  );
}

function AssigneeSelect({
  itemId,
  cycleId,
  value,
  name,
}: {
  itemId: string;
  cycleId: string;
  value: string | null;
  name: string;
}) {
  const t = useT();
  const qc = useQueryClient();
  const m = useMutation({
    mutationFn: (v: string) => testingApi.assignItem(itemId, v),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["testing", "cycle", cycleId] }),
  });
  return (
    <EntitySelect
      kind="member"
      className="field py-0.5 text-[12.5px]"
      noneLabel={t("testing.cycle.unassigned")}
      aria-label={t("testing.cycle.assignee")}
      hints={value ? { [value]: name } : undefined}
      value={value ?? ""}
      onChange={(v) => m.mutate(v)}
    />
  );
}

function Defects({ d }: { d: CycleView }) {
  const t = useT();
  if (d.defects.length === 0) return null;
  const open = d.defects.filter((x) => x.open).length;
  return (
    <section className="flex flex-col gap-2" aria-label={t("testing.cycle.defects")}>
      <SectionTitle
        aside={
          <span className="text-[12px] text-muted tabular">
            {t("testing.cycle.defectsOpen", { open, total: d.defects.length })}
          </span>
        }
      >
        {t("testing.cycle.defects")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {d.defects.map((x) => (
          <li
            key={x.id}
            className={`flex flex-wrap items-baseline gap-2 border-b border-hair py-1.5 ${x.open ? "" : "text-muted"}`}
          >
            {x.element_key ? (
              <Link
                to="/e/$key"
                params={{ key: x.element_key }}
                className="font-mono text-[12px] text-accent no-underline hover:underline"
              >
                {x.key}
              </Link>
            ) : (
              <span className="font-mono text-[12px]">{x.key}</span>
            )}
            <span className="min-w-0 flex-1 break-words">{x.summary}</span>
            {x.severity && (
              <span className="text-[12px]">
                {t(`testing.severity.${x.severity as "critical" | "high" | "medium" | "low"}`)}
              </span>
            )}
            <span className="text-[12px] text-muted">{x.status}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Pianifica casi: una cartella intera (con le sottocartelle) o un caso alla volta. */
function PlanDialog({ cycle, onClose }: { cycle: CycleView; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const spaces = useQuery({ queryKey: ["testing", "spaces"], queryFn: testingApi.spaces });
  const [space, setSpace] = useState("");
  const sp = space || (spaces.data?.items.find((s) => s.cases > 0) ?? spaces.data?.items[0])?.key || "";
  const plan = useQuery({
    queryKey: ["testing", "plan", sp, "folders"],
    queryFn: () => testingApi.plan({ space: sp, limit: 1 }),
    enabled: !!sp,
  });
  const byId = useMemo(() => new Map((plan.data?.folders ?? []).map((f) => [f.id, f])), [plan.data]);
  const [folder, setFolder] = useState("");
  const [caseRef, setCaseRef] = useState("");
  const [source, setSource] = useState("");
  const templates = useQuery({
    queryKey: ["testing", "plans", cycle.application?.id],
    queryFn: () => testingApi.cycles({ application: cycle.application?.id }),
  });
  const [matrix, setMatrix] = useState("");
  const variants = matrix
    .split(/\r?\n/)
    .map((x) => x.trim())
    .filter(Boolean);
  const [assignee, setAssignee] = useState("");
  const [done, setDone] = useState<{ added: number; skipped: number } | null>(null);
  const m = useMutation({
    mutationFn: () =>
      testingApi.planCases(
        cycle.id,
        source
          ? { from_cycle: source, assignee: assignee || undefined }
          : {
              variants,
              folder: folder || undefined,
              deep: true,
              cases: caseRef ? [caseRef] : undefined,
              assignee: assignee || undefined,
            },
      ),
    onSuccess: (r) => {
      setDone(r);
      setCaseRef("");
      void qc.invalidateQueries({ queryKey: ["testing", "cycle", cycle.id] });
    },
  });
  return (
    <Dialog title={t("testing.cycle.planTitle", { name: cycle.name })} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.qa.reuse")}</span>
          <Select className="field" value={source} onChange={(e) => setSource(e.target.value)}>
            <option value="">{t("testing.qa.library")}</option>
            {templates.data?.items
              .filter((c) => c.id !== cycle.id && c.origin === "native" && c.counts.planned)
              .map((c) => (
                <option key={c.id} value={c.id}>
                  {[c.name, c.version, c.change_number, c.counts.planned].filter(Boolean).join(" · ")}
                </option>
              ))}
          </Select>
        </label>
        <ErrorNote error={templates.error} />
        {source ? (
          <p className="m-0 text-muted">{t("testing.qa.reuseNote")}</p>
        ) : (
          <>
            {(spaces.data?.items.length ?? 0) > 1 && (
              <label className="flex flex-col gap-1">
                <span className="label">{t("testing.plan.space")}</span>
                <Select className="field" value={sp} onChange={(e) => (setSpace(e.target.value), setFolder(""))}>
                  {spaces.data!.items.map((s) => (
                    <option key={s.key} value={s.key}>
                      {s.name} ({s.key})
                    </option>
                  ))}
                </Select>
              </label>
            )}
            <label className="flex flex-col gap-1">
              <span className="label">{t("testing.cycle.planFolder")}</span>
              <Select className="field" value={folder} onChange={(e) => setFolder(e.target.value)}>
                <option value="">{t("testing.cycle.planNoFolder")}</option>
                {(plan.data?.folders ?? []).map((f) => (
                  <option key={f.id} value={f.id}>
                    {folderPathOf(f.id, byId)}
                  </option>
                ))}
              </Select>
              <span className="text-[12px] text-muted">{t("testing.cycle.planFolderHint")}</span>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("testing.cycle.planCase")}</span>
              <EntitySelect
                kind="element"
                types={["test_case"]}
                className="field"
                noneLabel={t("testing.cycle.planNoCase")}
                value={caseRef}
                onChange={(v) => setCaseRef(v)}
              />
            </label>
            <details className="rounded border border-rule p-3">
              <summary className="cursor-pointer font-semibold">{t("testing.qa.variants")}</summary>
              <label className="mt-2 flex flex-col gap-2 text-[13px]">
                {t("testing.qa.variantHint", { param1: "{{ruolo}}", param2: "{{canale}}" })}
                <textarea
                  className="field font-mono"
                  rows={4}
                  value={matrix}
                  onChange={(e) => setMatrix(e.target.value)}
                />
                <span role="status">{t("testing.qa.variantN", { n: variants.length || 1 })}</span>
              </label>
            </details>
          </>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.cycle.assignee")}</span>
          <EntitySelect
            kind="member"
            className="field"
            noneLabel={t("testing.cycle.unassigned")}
            value={assignee}
            onChange={(v) => setAssignee(v)}
          />
        </label>
        <ErrorNote error={m.error} />
        {done && (
          <p role="status" className="m-0 text-[13px]">
            {t("testing.cycle.planDone", { added: done.added, skipped: done.skipped })}
          </p>
        )}
        <div className="flex gap-2">
          <button className="btn btn-primary min-h-[44px]" disabled={m.isPending || (!source && !folder && !caseRef)}>
            {t("testing.cycle.planGo")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={onClose}>
            {t("testing.common.close")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
