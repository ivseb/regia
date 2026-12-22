import { useFilteredPages } from "../../components/Pages";
// Aderenza della pipeline alla politica e adozione guidata (DevSecOps).
// - Aderenza: la scheda «Chi la segue» della politica, per applicazione e per asset;
// - PipelineSection: la sezione «Pipeline» della scheda Produzione di un'applicazione o di un asset,
//   con l'elenco guidato «cosa manca» e il pulsante «Proponi la pipeline»;
// - AdoptionWizard: la procedura che genera i file, ne mostra le differenze e apre la pull request.
import { CriticalFunctionLabel } from "../../components/CriticalFunctionLabel";
import { Select } from "../../components/select";
import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  polApi,
  STATUS_NAME,
  MODE_NAME,
  type AdoptionInput,
  type AdoptionPR,
  type AdoptionRepo,
  type AdoptionSource,
  type AppAdherence,
  type ChecklistItem,
  type ControlState,
  type DiffLine,
  type PipelineApp,
  type PreviewFile,
  type Status,
} from "../../api/policyApi";
import { ErrorNote, SectionTitle, ago, Loading, useSingleSubmission } from "../../components/ui";
import { StatusBadge, StatusCounts } from "./PipelinePolicy";
import { ProblemActions } from "../../components/ProblemActions";
import { tr } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { AdherenceGuide, ObservedSection } from "./Observed";
import { useDebounced } from "../../lib/useDebounced";

const STATUSES: Status[] = ["out_of_policy", "partial", "not_on_pipeline", "adherent"];

function ControlPills({ controls }: { controls: ControlState[] }) {
  const list = controls.filter((c) => c.status !== "na");
  if (list.length === 0)
    return (
      <span className="text-[12.5px] text-muted">{tr("governance.pipelineadherence.policy_requires_no_controls")}</span>
    );
  return (
    <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
      {list.map((c) => {
        /* i18n-ok: classi CSS */ const tone =
          c.status === "ok"
            ? "border-hair text-fg"
            : c.status === "weaker"
              ? "border-rule font-semibold text-fg"
              : "border-danger font-semibold text-danger";
        const what =
          c.status === "ok"
            ? tr("governance.pipelineadherence.ok")
            : c.status === "missing"
              ? tr("governance.pipelineadherence.manca")
              : tr("governance.pipelineadherence.serve", {
                  p: MODE_NAME[c.observed ?? "off"].toLowerCase(),
                  p2: MODE_NAME[c.required].toLowerCase(),
                });
        return (
          <li
            key={c.key}
            className={`border px-1.5 py-0.5 text-[12px] ${tone}`}
            title={tr("governance.pipelineadherence.richiesto", {
              name: c.name,
              p: MODE_NAME[c.required].toLowerCase(),
            })}
          >
            {c.name}: {what}
          </li>
        );
      })}
    </ul>
  );
}

function ServiceRows({ app }: { app: AppAdherence }) {
  if (app.services.length === 0) {
    return (
      <p className="m-0 py-2 text-[12.5px] text-muted">
        {tr("governance.pipelineadherence.no_repository_or_service_linked", { class: app.class })}{" "}
        {app.required.map((c) => `${c.name} (${MODE_NAME[c.required].toLowerCase()})`).join(", ") || "nessuno"}.
      </p>
    );
  }
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {app.services.map((s) => (
        <li key={s.id} className="flex flex-col gap-1.5 border-t border-hair py-2.5">
          <span className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
            <span className="font-medium">{s.name}</span>
            {s.repository && <span className="font-mono text-[12px] text-muted">{s.repository}</span>}
            <StatusBadge status={s.status} />
            {s.last_run && (
              <span className="text-[12px] text-muted">
                {tr("governance.pipelineadherence.last_outcome", { ago: ago(s.last_run) })}
              </span>
            )}
          </span>
          {s.status === "not_on_pipeline" ? (
            <span className="text-[12.5px] text-muted">
              {tr("governance.pipelineadherence.no_control_outcome_and")}
            </span>
          ) : (
            <ControlPills controls={s.controls} />
          )}
        </li>
      ))}
    </ul>
  );
}

// ---------------------------------------------------------------------
// Cosa fanno oggi le pipeline (anche senza politica)

// ---------------------------------------------------------------------
// Portafoglio

/** Chi segue la politica: la scheda «Chi la segue» di Configurazione → Politica della pipeline. */
export function Adherence() {
  const q = useQuery({ queryKey: ["pol-adherence"], queryFn: polApi.adherence });
  const d = q.data;
  const [view, setView] = useState<"app" | "asset">("app");
  const [filter, setFilter] = useState<Status | "">("");
  const [open, setOpen] = useState<string | null>(null);
  const [wizard, setWizard] = useState<AppAdherence | null>(null);
  const apps = (d?.applications ?? []).filter((a) => !filter || a.status === filter);
  const pager = useFilteredPages(
    apps,
    (a) => [a.key, a.name, a.code, ...a.services.map((s) => s.name)],
    20,
    -1,
    String(filter),
  );
  return (
    <>
      <div className="flex min-w-0 flex-col gap-7">
        <ErrorNote error={q.error} />
        {q.isPending && <Loading className="m-0 text-muted" />}
        {d && !d.configured && <AdherenceGuide obs={d.observed} />}
        {d && !d.configured && d.observed && <ObservedSection obs={d.observed} configured={false} />}
        {d?.configured && (
          <>
            <section
              aria-label={tr("governance.compliance.in_summary")}
              className="grid grid-cols-1 gap-x-10 gap-y-5 border-y-2 border-rule py-4 md:grid-cols-2"
            >
              <StatusCounts c={d.apps} label={tr("governance.compliance.applicazioni")} />
              <StatusCounts
                c={d.services}
                label={
                  d.unassigned_services
                    ? tr("governance.pipelineadherence.services_more_without_application", { n: d.unassigned_services })
                    : tr("governance.devsecops.servizi")
                }
              />
            </section>

            <section className="flex flex-col gap-2" aria-label={tr("governance.compliance.controlli")}>
              <SectionTitle
                aside={
                  <span className="text-[12px] text-muted">
                    {tr("governance.pipelineadherence.services_linked_to_applications_for")}
                  </span>
                }
              >
                {tr("governance.pipelineadherence.which_controls_missing")}
              </SectionTitle>
              <ul className="m-0 flex list-none flex-col p-0">
                {d.gaps.map((g) => {
                  const total = g.ok + g.missing + g.weaker;
                  if (total === 0) return null;
                  return (
                    <li
                      key={g.key}
                      className="grid grid-cols-1 items-center gap-x-4 gap-y-1 border-b border-hair py-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)_minmax(0,1fr)]"
                    >
                      <span className="font-medium">{g.name}</span>
                      <div
                        className="flex h-2 w-full overflow-hidden bg-hair"
                        role="img"
                        aria-label={tr("governance.pipelineadherence.compliant_too_weak_missing", {
                          ok: g.ok,
                          weaker: g.weaker,
                          missing: g.missing,
                        })}
                      >
                        <span className="bg-ok" style={{ width: `${(g.ok / total) * 100}%` }} />
                        <span className="bg-fg" style={{ width: `${(g.weaker / total) * 100}%` }} />
                        <span className="bg-danger" style={{ width: `${(g.missing / total) * 100}%` }} />
                      </div>
                      <span className="text-[12.5px] text-muted tabular">
                        {tr("governance.pipelineadherence.compliant_weakest", { ok: g.ok, weaker: g.weaker })}{" "}
                        <span className={g.missing ? "font-semibold text-danger" : ""}>
                          {tr("governance.pipelineadherence.mancanti", { missing: g.missing })}
                        </span>
                      </span>
                    </li>
                  );
                })}
              </ul>
            </section>

            <section className="flex flex-col gap-3" aria-label={tr("governance.pipelineadherence.elenco")}>
              <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-b-2 border-rule pb-2">
                <div role="tablist" aria-label={tr("governance.vulnerabilities.vista")} className="flex gap-4">
                  {(
                    [
                      ["app", tr("governance.vulnerabilities.per_application")],
                      ["asset", tr("governance.devsecops.per_asset")],
                    ] as const
                  ).map(([k, n]) => (
                    <button
                      key={k}
                      role="tab"
                      aria-selected={view === k}
                      onClick={() => setView(k)}
                      className={`bg-transparent p-0 pb-1 ${view === k ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`}
                    >
                      {n}
                    </button>
                  ))}
                </div>
                {view === "app" && pager.controls}
                {view === "app" && (
                  <div
                    role="group"
                    aria-label={tr("governance.pipelineadherence.status_filter")}
                    className="ml-auto flex flex-wrap gap-1.5"
                  >
                    <button
                      className={`border px-2 py-0.5 text-[12.5px] ${filter === "" ? "border-accent bg-sel font-semibold text-accent" : "border-hair text-muted"}`}
                      aria-pressed={filter === ""}
                      onClick={() => setFilter("")}
                    >
                      {tr("governance.pipelineadherence.tutte", { total: d.apps.total })}
                    </button>
                    {STATUSES.map((s) => (
                      <button
                        key={s}
                        className={`border px-2 py-0.5 text-[12.5px] ${filter === s ? "border-accent bg-sel font-semibold text-accent" : "border-hair text-muted"}`}
                        aria-pressed={filter === s}
                        onClick={() => setFilter(filter === s ? "" : s)}
                      >
                        {STATUS_NAME[s]} {d.apps[s]}
                      </button>
                    ))}
                  </div>
                )}
              </div>
              {view === "app" && pager.controls}
              {view === "app" && (
                <ul className="m-0 flex list-none flex-col p-0">
                  {apps.length === 0 && (
                    <li className="py-3 text-muted">
                      {tr("governance.pipelineadherence.no_application_in_this_status")}
                    </li>
                  )}
                  {pager.items.map((a) => (
                    <li key={a.id} className="border-b border-hair py-2.5">
                      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <button
                          className="flex min-w-0 flex-1 basis-[220px] flex-col items-start bg-transparent p-0 text-left"
                          aria-expanded={open === a.id}
                          onClick={() => setOpen(open === a.id ? null : a.id)}
                        >
                          <span className="font-medium">
                            {a.name}
                            {a.supports_critical_function && <CriticalFunctionLabel className="ml-2" />}
                          </span>
                          <span className="text-[12px] text-muted">
                            {tr("governance.pipelineadherence.classe", {
                              key: a.key,
                              class: a.class,
                              length: a.services.length,
                            })}{" "}
                            {tr("governance.pipelineadherence.service_n", { count: a.services.length })}
                          </span>
                        </button>
                        <StatusBadge status={a.status} />
                        <Link
                          to="/e/$key"
                          params={{ key: a.key }}
                          search={{ tab: "production" }}
                          className="text-[12.5px]"
                        >
                          {tr("governance.pipelineadherence.scheda")}
                        </Link>
                      </div>
                      {a.missing.length > 0 && open !== a.id && (
                        <p className="m-0 mt-1 text-[12.5px] text-muted">
                          {tr("governance.pipelineadherence.to_resolve")}{" "}
                          {a.missing.map((k) => d.gaps.find((g) => g.key === k)?.name ?? k).join(", ")}
                        </p>
                      )}
                      {open === a.id && (
                        <div className="mt-2 pl-0 md:pl-3">
                          <ServiceRows app={a} />
                          {a.status !== "adherent" && (
                            <div className="pt-1">
                              <button className="btn" onClick={() => setWizard(a)}>
                                {tr("governance.pipelineadherence.propose_the_pipeline")}
                              </button>
                            </div>
                          )}
                          {a.status !== "adherent" && (
                            <div className="pt-3">
                              <ProblemActions
                                kind="adherence"
                                refKey={a.key}
                                control={a.missing.map((k) => d.gaps.find((g) => g.key === k)?.name ?? k).join(", ")}
                              />
                            </div>
                          )}
                        </div>
                      )}
                    </li>
                  ))}
                </ul>
              )}
              {view === "asset" && (
                <ul className="m-0 flex list-none flex-col p-0">
                  {d.assets.length === 0 && (
                    <li className="py-3 text-muted">
                      {tr("governance.pipelineadherence.no_logical_asset_with_applications")}
                    </li>
                  )}
                  {d.assets.map((a) => (
                    <li key={a.id} className="flex flex-col gap-1.5 border-b border-hair py-2.5">
                      <Link
                        to="/e/$key"
                        params={{ key: a.key }}
                        search={{ tab: "production" }}
                        className="font-medium no-underline"
                      >
                        {a.name}
                      </Link>
                      <StatusCounts
                        c={a.applications}
                        label={tr("governance.pipelineadherence.n_applications", { count: a.applications.total })}
                      />
                    </li>
                  ))}
                </ul>
              )}
              {d.truncated && (
                <p className="m-0 text-[12.5px] text-muted">
                  {tr("governance.pipelineadherence.list_limited_to_first_applications")}
                </p>
              )}
            </section>
            {d.observed && (
              <details className="border-t-2 border-rule pt-3">
                <summary className="cursor-pointer py-1 font-semibold">{tr("adherence.osservata.show")}</summary>
                <div className="pt-3">
                  <ObservedSection obs={d.observed} configured />
                </div>
              </details>
            )}
          </>
        )}
      </div>
      {wizard && (
        <AdoptionWizard app={{ id: wizard.id, key: wizard.key, name: wizard.name }} onClose={() => setWizard(null)} />
      )}
    </>
  );
}

// ---------------------------------------------------------------------
// Scheda «Pipeline» di un'applicazione o di un asset

export function PipelineSection({ refKey }: { refKey: string }) {
  const q = useQuery({ queryKey: ["pol-pipeline", refKey], queryFn: () => polApi.pipeline(refKey) });
  if (q.isPending) return null;
  if (!q.data) return <ErrorNote error={q.error} />;
  const { pipeline: v, adoptions } = q.data;
  if (v.applications.length === 0) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-4"
      aria-label={tr("governance.pipelineadherence.pipeline_and_policy")}
    >
      <SectionTitle
        aside={
          <span className="flex gap-3 text-[12.5px]">
            <Link to="/settings/devsecops/policy" search={{ tab: "adherence" }}>
              {tr("governance.pipelineadherence.aderenza")}
            </Link>
            {v.can_configure && (
              <Link to="/settings/devsecops/policy" search={{ tab: "matrix" }}>
                {tr("governance.pipelineadherence.politica")}
              </Link>
            )}
          </span>
        }
      >
        {tr("governance.pipelineadherence.pipeline_and_policy")}
      </SectionTitle>
      {v.applications.map((a) => (
        <AppPipelineCard key={a.application.id} a={a} prs={adoptions[a.application.id] ?? []} refKey={refKey} />
      ))}
    </section>
  );
}

function ItemMark({ state }: { state: ChecklistItem["state"] }) {
  const m = {
    ok: ["✓", "text-ok", tr("governance.pipelineadherence.done_2")],
    todo: ["!", "text-danger", tr("governance.pipelineadherence.da_fare")],
    info: ["…", "text-muted", tr("governance.devsecops.in_progress")],
  }[state];
  return (
    <span className={`w-4 shrink-0 text-center font-bold ${m[1]}`} aria-label={m[2]} role="img">
      {m[0]}
    </span>
  );
}

function ItemAction({
  item,
  onPropose,
  canConfigure,
}: {
  item: ChecklistItem;
  onPropose: () => void;
  canConfigure: boolean;
}) {
  switch (item.action) {
    case "propose":
      return canConfigure ? (
        <button className="btn py-1" onClick={onPropose}>
          {tr("governance.pipelineadherence.propose_the_pipeline")}
        </button>
      ) : null;
    case "policy":
      return canConfigure ? (
        <Link to="/settings/devsecops/policy" search={{ tab: "matrix" }} className="text-[12.5px]">
          {tr("governance.pipelineadherence.define_policy")}
        </Link>
      ) : null;
    case "template":
      return canConfigure ? (
        <Link to="/settings/devsecops/policy" search={{ tab: "adoption" }} className="text-[12.5px]">
          {tr("governance.pipelineadherence.configure_templates")}
        </Link>
      ) : null;
    case "repository":
    case "github":
      return canConfigure ? (
        <Link
          to="/settings/integrations/github"
          search={{ tab: item.action === "github" ? "integrations" : "repository" }}
          className="text-[12.5px]"
        >
          {item.action === "github"
            ? tr("governance.pipelineadherence.connect_github")
            : tr("governance.pipelineadherence.associate_a_repository")}
        </Link>
      ) : null;
  }
  return null;
}

function AppPipelineCard({ a, prs, refKey }: { a: PipelineApp; prs: AdoptionPR[]; refKey: string }) {
  const app = a.application;
  const [wizard, setWizard] = useState(false);
  const qc = useQueryClient();
  const sync = useMutation({
    mutationFn: () => polApi.syncAdoptions(app.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["pol-pipeline", refKey] }),
  });
  const items = a.items;
  const todo = items.some((i) => i.state === "todo" && i.action === "propose");
  return (
    <div className="flex flex-col gap-3 border-t border-hair pt-3">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <Link
          to="/e/$key"
          params={{ key: app.key }}
          search={{ tab: "production" }}
          className="font-semibold no-underline"
        >
          {app.name}
        </Link>
        {a.configured && <StatusBadge status={app.status} />}
        {a.configured && (
          <span className="text-[12.5px] text-muted">
            {tr("governance.pipelineadherence.policy_class_v", { class: app.class, version: a.version })}
          </span>
        )}
      </div>
      {a.configured && app.required.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {tr("governance.pipelineadherence.richiesti")}{" "}
          {app.required.map((c) => `${c.name} (${MODE_NAME[c.required].toLowerCase()})`).join(", ")}.
        </p>
      )}
      <div>
        <span className="label text-muted">{tr("governance.pipelineadherence.what_is_missing_2")}</span>
        <ul className="m-0 mt-1 flex list-none flex-col p-0">
          {items.map((it) => (
            <li
              key={it.key}
              className="grid grid-cols-[16px_minmax(0,1fr)] gap-x-2 gap-y-0.5 border-b border-hair py-1.5 md:grid-cols-[16px_minmax(0,1fr)_auto]"
            >
              <ItemMark state={it.state} />
              <span className="min-w-0">
                <span className={it.state === "ok" ? "text-muted" : "font-medium"}>{it.label}</span>
                {it.detail && <span className="block text-[12.5px] text-muted">{it.detail}</span>}
              </span>
              <span className="col-start-2 md:col-start-3">
                <ItemAction item={it} canConfigure={a.can_configure} onPropose={() => setWizard(true)} />
              </span>
            </li>
          ))}
        </ul>
      </div>
      {app.services.length > 0 && <ServiceRows app={app} />}
      {prs.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="flex items-center gap-3">
            <span className="label text-muted">{tr("governance.pipelineadherence.adoption_pull_request")}</span>
            {a.can_configure && prs.some((p) => p.state === "open") && (
              <button className="btn py-0.5 text-[12px]" disabled={sync.isPending} onClick={() => sync.mutate()}>
                {sync.isPending
                  ? tr("governance.pipelineadherence.controllo")
                  : tr("governance.pipelineadherence.update_status")}
              </button>
            )}
          </span>
          <ul className="m-0 flex list-none flex-col p-0">
            {prs.slice(0, 5).map((p) => (
              <PRRow key={p.id} p={p} />
            ))}
          </ul>
          <ErrorNote error={sync.error} />
        </div>
      )}
      {a.can_configure && a.configured && !todo && app.status !== "adherent" && (
        <div>
          <button className="btn" onClick={() => setWizard(true)}>
            {tr("governance.pipelineadherence.propose_the_pipeline")}
          </button>
        </div>
      )}
      {wizard && (
        <AdoptionWizard
          app={{ id: app.id, key: app.key, name: app.name }}
          onClose={() => {
            setWizard(false);
            qc.invalidateQueries({ queryKey: ["pol-pipeline", refKey] });
          }}
        />
      )}
    </div>
  );
}

const prState = (): Record<AdoptionPR["state"], [string, string]> => ({
  open: [tr("governance.vulnapi.aperta"), "border-rule text-fg"],
  merged: [tr("governance.pipelineadherence.unita"), "border-ok text-ok"],
  closed: [tr("governance.pipelineadherence.closed_without_merging"), "border-hair text-muted"],
});

function PRRow({ p }: { p: AdoptionPR }) {
  return (
    <li className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5">
      <a href={p.url} target="_blank" rel="noreferrer" className="font-mono text-[12.5px]">
        #{p.number}
      </a>
      <span className={`border px-1.5 text-[11.5px] font-semibold ${prState()[p.state][1]}`}>
        {prState()[p.state][0]}
      </span>
      <span className="min-w-0 text-[12.5px]">{p.repository}</span>
      <span className="text-[12px] text-muted">
        {p.class ? tr("governance.pipelineadherence.class_2", { class: p.class }) : ""}
        {p.policy_version
          ? tr("governance.pipelineadherence.policy_v", { policy_version: p.policy_version })
          : ""} · {ago(p.created_at)}
      </span>
      {p.last_error && <span className="basis-full text-[12px] text-danger">{p.last_error}</span>}
    </li>
  );
}

// ---------------------------------------------------------------------
// Procedura guidata

function DiffView({ lines }: { lines: DiffLine[] }) {
  // Si mostrano le righe modificate con tre righe di contesto; il resto si piega.
  const keep = new Set<number>();
  lines.forEach((l, i) => {
    if (l.op !== " ") for (let j = Math.max(0, i - 3); j <= Math.min(lines.length - 1, i + 3); j++) keep.add(j);
  });
  const rows: { i: number; l: DiffLine | null; skipped?: number }[] = [];
  let skip = 0;
  lines.forEach((l, i) => {
    if (keep.has(i) || lines.length <= 14) {
      if (skip) rows.push({ i: -i, l: null, skipped: skip });
      skip = 0;
      rows.push({ i, l });
    } else skip++;
  });
  if (skip) rows.push({ i: -1, l: null, skipped: skip });
  return (
    <pre
      className="m-0 max-h-[320px] overflow-auto border border-hair bg-field font-mono text-[12px] leading-[1.5]"
      tabIndex={0}
      aria-label={tr("governance.pipelineadherence.file_differences")}
    >
      {rows.map((r) =>
        r.l ? (
          <div
            key={r.i}
            className={`flex whitespace-pre ${r.l.op === "+" ? "bg-sel" : r.l.op === "-" ? "text-danger" : "text-muted"}`}
          >
            <span className="w-6 shrink-0 select-none text-center font-bold">{r.l.op === " " ? "" : r.l.op}</span>
            <span>{r.l.text || " "}</span>
          </div>
        ) : (
          <div key={r.i} className="px-6 text-muted">
            {tr("governance.pipelineadherence.rows_unchanged", { count: r.skipped ?? 0 })}
          </div>
        ),
      )}
    </pre>
  );
}

const FILE_STATUS: Record<PreviewFile["status"], string> = {
  get new() {
    return tr("governance.pipelineadherence.nuovo");
  },
  get changed() {
    return tr("governance.pipelineadherence.to_update");
  },
  get unchanged() {
    return tr("governance.pipelineadherence.already_same");
  },
};

export function AdoptionWizard({
  app,
  onClose,
}: {
  app: { id: string; key: string; name: string };
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    box.current?.focus();
  }, []);
  const opts = useQuery({ queryKey: ["pol-adoption", app.id], queryFn: () => polApi.options(app.id) });
  const [srcIdx, setSrcIdx] = useState(0);
  const [picked, setPicked] = useState<string[] | null>(null);
  const [params, setParams] = useState<Record<string, string>>({});
  const [repoId, setRepoId] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const delayedSearch = useDebounced(search.trim(), 300);
  const found = useQuery({
    queryKey: ["pol-repos", delayedSearch],
    queryFn: () => polApi.repositories(delayedSearch),
    enabled: delayedSearch.length >= 2,
  });
  const o = opts.data;
  const repos: AdoptionRepo[] = [
    ...(o?.repositories ?? []),
    ...(found.data?.items ?? []).filter((r) => !(o?.repositories ?? []).some((x) => x.id === r.id)),
  ];
  // Il primo repository associato all'applicazione è già scelto.
  const repo = repoId === null ? (o?.repositories.find((r) => r.mapped || r.suggested)?.id ?? "") : repoId;
  const repoRow = repos.find((r) => r.id === repo);
  // Un repository decide l'integrazione e quindi il profilo dei template.
  const src: AdoptionSource | undefined =
    (repoRow && o?.sources.find((x) => x.integration_id === repoRow.integration_id)) || o?.sources[srcIdx];
  const templates = picked ?? src?.templates.filter((t) => t.default).map((t) => t.key) ?? [];
  const input: AdoptionInput = {
    application_id: app.id,
    templates,
    params,
    ...(repo
      ? { repository_id: repo }
      : src?.integration_id
        ? { integration_id: src.integration_id }
        : { profile_id: src?.profile_id }),
  };
  const delayedInput = useDebounced(input, 300);
  const preview = useQuery({
    queryKey: ["pol-preview", JSON.stringify(delayedInput)],
    queryFn: () => polApi.preview(delayedInput),
    enabled: !!src && templates.length > 0,
    placeholderData: keepPreviousData,
    retry: false,
  });
  const pv = preview.data;
  const open = useSingleSubmission({
    mutationFn: () => polApi.openPR(input),
    onSuccess: () => {
      for (const k of ["pol-pipeline", "pol-adoption", "pol-adherence"]) qc.invalidateQueries({ queryKey: [k] });
    },
  });
  const [downloadError, setDownloadError] = useState<unknown>(null);
  const download = async () => {
    setDownloadError(null);
    try {
      const { blob, name } = await polApi.download(input);
      const a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 2000);
    } catch (e) {
      setDownloadError(e);
    }
  };
  const changed = pv?.files.some((f) => f.status !== "unchanged") ?? false;
  const openPR = pv
    ? o?.adoptions.find((a) => a.state === "open" && a.repository.toLowerCase() === pv.repository.toLowerCase())
    : undefined;
  const canPR = !!pv && !!repo && pv.can_open_pr && changed && !openPR;
  const created = open.data;

  return (
    <div
      className="fixed inset-0 z-[70] flex items-start justify-center bg-black/40 px-0 pt-0 md:px-4 md:pt-[4vh]"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        ref={box}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-label={tr("governance.pipelineadherence.propose_the_pipeline_for", { name: app.name })}
        onKeyDown={(e) => e.key === "Escape" && onClose()}
        className="flex max-h-screen w-full max-w-[920px] flex-col overflow-y-auto border-[1.5px] border-rule bg-bg outline-none md:max-h-[92vh]"
      >
        <header className="flex items-start gap-3 border-b-2 border-rule px-4 py-3 md:px-5">
          <div className="min-w-0 flex-1">
            <span className="font-mono text-[11.5px] text-muted">{app.key}</span>
            <h2 className="m-0 text-[20px] leading-tight font-bold">
              {tr("governance.pipelineadherence.propose_the_pipeline_to", { name: app.name })}
            </h2>
          </div>
          <button className="btn" onClick={onClose} aria-label={tr("governance.compliance.close")}>
            {tr("governance.compliance.close")}
          </button>
        </header>

        <div className="flex flex-col gap-6 px-4 py-4 md:px-5">
          <ErrorNote error={opts.error} />
          {opts.isPending && <Loading className="m-0 text-muted" />}
          {o && o.sources.length === 0 && (
            <p className="m-0 max-w-xl">
              <Trans
                k="governance.pipelineadherence.no_pipeline_profile_has_template"
                slots={{
                  link: (
                    <Link to="/settings/devsecops/policy" search={{ tab: "adoption" }} onClick={onClose}>
                      {tr("governance.pipelineadherence.pipeline_policy_adoption")}
                    </Link>
                  ),
                }}
              />
            </p>
          )}

          {created && (
            <div className="flex flex-col gap-2 border-l-2 border-ok pl-3" role="status">
              <p className="m-0 text-[15px] font-semibold">
                {tr("governance.pipelineadherence.pull_request_open_on", {
                  number: created.number,
                  repository: created.repository,
                })}
              </p>
              <p className="m-0">
                <a href={created.url} target="_blank" rel="noreferrer">
                  {tr("governance.pipelineadherence.open_on_github")}
                </a>
                {tr("governance.pipelineadherence.when_you_merge_the_status")}
              </p>
              <div>
                <button className="btn btn-primary" onClick={onClose}>
                  {tr("governance.pipelineadherence.fatto")}
                </button>
              </div>
            </div>
          )}

          {o && src && !created && (
            <>
              <section className="flex flex-col gap-3" aria-label={tr("governance.pipelineadherence.template")}>
                <SectionTitle>{tr("governance.pipelineadherence.1_what_to_propose")}</SectionTitle>
                {o.sources.length > 1 && (
                  <label className="flex max-w-md flex-col gap-1">
                    <span className="label">{tr("governance.pipelineadherence.template_profile")}</span>
                    <Select
                      className="field"
                      value={srcIdx}
                      onChange={(e) => {
                        setSrcIdx(Number(e.target.value));
                        setPicked(null);
                        setRepoId(null);
                      }}
                    >
                      {o.sources.map((s, i) => (
                        <option key={i} value={i}>
                          {s.profile}
                          {s.integration ? ` · ${s.integration}` : tr("governance.pipelineadherence.solo_file")}
                        </option>
                      ))}
                    </Select>
                  </label>
                )}
                <ul className="m-0 flex list-none flex-col p-0">
                  {src.templates.map((t) => (
                    <li key={t.key} className="border-b border-hair py-2">
                      <label className="flex cursor-pointer items-start gap-2.5">
                        <input
                          type="checkbox"
                          className="mt-1"
                          checked={templates.includes(t.key)}
                          onChange={(e) =>
                            setPicked(e.target.checked ? [...templates, t.key] : templates.filter((k) => k !== t.key))
                          }
                        />
                        <span className="min-w-0">
                          <span className="font-medium">{t.name}</span>
                          {t.description && <span className="block text-[12.5px] text-muted">{t.description}</span>}
                          <span className="block break-all font-mono text-[12px] text-muted">{t.uses}</span>
                          {t.needs.length > 0 && (
                            <span className="block text-[12px] text-muted">
                              {tr("governance.pipelineadherence.requires")} {t.needs.join(", ")}
                            </span>
                          )}
                        </span>
                      </label>
                    </li>
                  ))}
                </ul>
                {src.params.length > 0 && (
                  <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                    {src.params.map((p) => (
                      <label key={p.key} className="flex flex-col gap-1">
                        <span className="label">{p.label}</span>
                        {p.options && p.options.length > 0 ? (
                          <Select
                            className="field"
                            value={params[p.key] ?? p.default ?? ""}
                            onChange={(e) => setParams({ ...params, [p.key]: e.target.value })}
                          >
                            {p.options.map((x) => (
                              <option key={x}>{x}</option>
                            ))}
                          </Select>
                        ) : (
                          <input
                            className="field"
                            value={params[p.key] ?? p.default ?? ""}
                            onChange={(e) => setParams({ ...params, [p.key]: e.target.value })}
                          />
                        )}
                      </label>
                    ))}
                  </div>
                )}
              </section>

              <section className="flex flex-col gap-3" aria-label={tr("governance.devsecops.repository")}>
                <SectionTitle>{tr("governance.pipelineadherence.2_repository")}</SectionTitle>
                <div role="radiogroup" aria-label={tr("governance.devsecops.repository")} className="flex flex-col">
                  {repos.map((r) => (
                    <label key={r.id} className="flex cursor-pointer items-baseline gap-2.5 border-b border-hair py-2">
                      <input type="radio" name="repo" checked={repo === r.id} onChange={() => setRepoId(r.id)} />
                      <span className="font-mono text-[12.5px]">{r.full_name}</span>
                      <span className="text-[12px] text-muted">
                        {r.mapped
                          ? tr("governance.pipelineadherence.associated_with_this_application")
                          : r.suggested
                            ? tr("governance.pipelineadherence.proposed_for_this_application")
                            : tr("governance.pipelineadherence.other_repository")}
                      </span>
                    </label>
                  ))}
                  <label className="flex cursor-pointer items-baseline gap-2.5 border-b border-hair py-2">
                    <input type="radio" name="repo" checked={repo === ""} onChange={() => setRepoId("")} />
                    <span>{tr("governance.pipelineadherence.no_repository_only_the_files")}</span>
                  </label>
                </div>
                <label className="flex max-w-sm flex-col gap-1">
                  <span className="label">{tr("governance.pipelineadherence.search_another_repository")}</span>
                  <input
                    className="field"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder={tr("governance.pipelineadherence.nome_del_repository")}
                  />
                </label>
                {delayedSearch.length >= 2 && found.data && found.data.items.length === 0 && (
                  <p className="m-0 text-[12.5px] text-muted">
                    {tr("governance.pipelineadherence.no_repository_found_with_that")}
                  </p>
                )}
              </section>

              <section
                className="flex flex-col gap-3"
                aria-label={tr("governance.pipelineadherence.anteprima")}
                aria-busy={preview.isFetching}
              >
                <SectionTitle
                  aside={
                    pv && (
                      <span className="text-[12px] text-muted">
                        {tr("governance.pipelineadherence.policy_class_v_2", {
                          class: pv.class,
                          policy_version: pv.policy_version,
                        })}
                      </span>
                    )
                  }
                >
                  {tr("governance.pipelineadherence.3_file_preview")}
                </SectionTitle>
                <ErrorNote error={preview.error} />
                {pv && (
                  <div className={`flex flex-col gap-4 ${preview.isFetching ? "opacity-60" : ""}`}>
                    <p className="m-0 text-[12.5px] text-muted">
                      {tr("governance.pipelineadherence.required_controls")}{" "}
                      {pv.controls
                        .filter((c) => c.mode !== "off")
                        .map((c) => `${c.name} (${MODE_NAME[c.mode].toLowerCase()})`)
                        .join(", ") || "nessuno"}
                      .
                    </p>
                    {pv.uncovered.length > 0 && (
                      <p className="m-0 border-l-2 border-rule pl-3 text-[12.5px]">
                        <Trans
                          k="governance.pipelineadherence.selected_templates_do_not_declare"
                          slots={{ checks: <strong>{pv.uncovered.join(", ")}</strong> }}
                        />
                      </p>
                    )}
                    {pv.warnings.map((w, i) => (
                      <p key={i} className="m-0 border-l-2 border-rule pl-3 text-[12.5px]">
                        {w}
                      </p>
                    ))}
                    {pv.files.map((f) => (
                      <div key={f.path} className="flex min-w-0 flex-col gap-1.5">
                        <div className="flex flex-wrap items-baseline gap-x-3">
                          <span className="font-mono text-[12.5px] font-semibold break-all">{f.path}</span>
                          <span className="text-[12px] text-muted">{FILE_STATUS[f.status]}</span>
                          {f.status !== "unchanged" && (
                            <span className="text-[12px] tabular text-muted">
                              +{f.added} −{f.removed}
                            </span>
                          )}
                        </div>
                        {f.status !== "unchanged" ? (
                          <DiffView lines={f.diff} />
                        ) : (
                          <p className="m-0 text-[12.5px] text-muted">
                            {tr("governance.pipelineadherence.repository_already_has_this")}
                          </p>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </section>

              {pv && (
                <footer className="flex flex-col gap-2 border-t-2 border-rule pt-3">
                  <ErrorNote error={open.error} />
                  <ErrorNote error={downloadError} />
                  <div className="flex flex-wrap items-center gap-3">
                    {canPR && (
                      <button className="btn btn-primary" disabled={open.isPending} onClick={() => open.mutate()}>
                        {open.isPending
                          ? tr("governance.pipelineadherence.i_open_the_pull_request")
                          : tr("governance.pipelineadherence.open_the_pull_request_on", { repository: pv.repository })}
                      </button>
                    )}
                    <button className="btn" onClick={download}>
                      {tr("governance.pipelineadherence.download_zip_files")}
                    </button>
                  </div>
                  {openPR && (
                    <p className="m-0 border-l-2 border-rule pl-3 text-[12.5px]">
                      <Trans
                        k="governance.pipelineadherence.a_pull_request_already_exists"
                        slots={{
                          link: (
                            <a href={openPR.url} target="_blank" rel="noreferrer">
                              #{openPR.number}
                            </a>
                          ),
                        }}
                      />
                    </p>
                  )}
                  {!canPR && !openPR && (
                    <p className="m-0 text-[12.5px] text-muted">
                      {!repo
                        ? tr("governance.pipelineadherence.choose_a_repository_to_open")
                        : !changed
                          ? tr("governance.pipelineadherence.repository_already_aligned")
                          : pv.can_open_reason}
                    </p>
                  )}
                  {canPR && pv.can_open_reason && <p className="m-0 text-[12.5px] text-muted">{pv.can_open_reason}</p>}
                  <p className="m-0 text-[12px] text-muted">
                    {tr("governance.pipelineadherence.regia_crea_un_branch_e")}
                  </p>
                </footer>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}
