import { Pages } from "../../components/Pages";
import { useDebounced } from "../../casaApi";
import { Avviato } from "./Avviato";
// Elenco dei progetti (/progetti) e «Nuovo progetto» (/progetti/nuovo).
import { BriefEntry } from "../BriefEntry";
import { RAG_LABEL, type RAG } from "../../reportApi";
import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader, useMe } from "../../shell";
import { EntitySelect } from "../../select";
import { EmptyState } from "../../emptyState";
import { ErrorNote, Loading, date, useInvioUnico } from "../../ui";
import { pianodocApi } from "../../pianodocApi";
import {
  projectKeys,
  projectsApi,
  type ProgramSummary,
  type ProjectSummary,
  type SystemTemplate,
  type Template,
} from "../../projectsApi";
import { useTypeNames } from "../../typesApi";
import { useT } from "../../i18n/react";
import { ItemLink, ProgressBar, SignalName } from "./shared";
import { PortfolioMap } from "./PortfolioMap";
import { MyParts } from "./ParteCruscotto";

function dates(p: ProjectSummary, none: string): string {
  if (p.start && p.end) return `${date(p.start)} – ${date(p.end)}`;
  return p.end || p.start ? date(p.end ?? p.start) : none;
}

/** Chiuso o annullato: semaforo, ritardi e cancelli in attesa non dicono più niente. */
function ended(p: ProjectSummary): boolean {
  return p.state_category === "done" || p.state_category === "cancelled";
}

const th = "label border-b-2 border-rule px-2 py-2 text-left font-semibold text-muted";
const td = "border-b border-hair px-2 py-2 align-top";

export function ProjectsPage() {
  const t = useT();
  const tn = useTypeNames();
  // Quando il modulo è spento, lo storico resta raggiungibile con «Anche i chiusi».
  const [closed, setClosed] = useState(false);
  const [term, setTerm] = useState("");
  const [held, setHeld] = useState(false);
  const [attention, setAttention] = useState(false);
  // Passo 6: la scheda «Semafori» (mappa del portafoglio) c'è sempre.
  // «Stato dei progetti» dalla graduatoria apre /progetti#semafori.
  const [tab, setTab] = useState<"progetti" | "programmi" | "semafori">(() =>
    window.location.hash === "#semafori" ? "semafori" : "progetti",
  );
  const settings = useQuery({
    queryKey: ["project-settings-default"],
    queryFn: () => projectsApi.settings(),
    retry: false,
  });
  const programs = useQuery({
    queryKey: [...projectKeys.programs, true],
    queryFn: () => projectsApi.programs(true),
    retry: false,
  });
  const withPrograms =
    !!settings.data?.programs_enabled ||
    !!programs.data?.items.some((p) => closed || !["cancelled", "done"].includes(p.state_category));
  const onPrograms = withPrograms && tab === "programmi";
  const onMap = tab === "semafori";
  const tabKeys = withPrograms ? (["progetti", "programmi", "semafori"] as const) : (["progetti", "semafori"] as const);
  // Si parte dai soli aperti; con «anche i chiusi» l'elenco include i progetti completati o annullati.
  const needle = useDebounced(term.trim(), 240);
  const stateKey = JSON.stringify([closed, needle]);
  const [pos, setPos] = useState({ key: "", page: 0 });
  const page = pos.key === stateKey ? pos.page : 0;
  const q = useQuery({
    queryKey: [...projectKeys.list, closed, needle, page],
    queryFn: () => projectsApi.list(closed, needle, page * 25, 25),
    enabled: !onPrograms && !onMap,
  });
  const none = t("progetti.list.noDates");
  const all = q.data?.items ?? [];
  const items = all.filter((p) => (!held || p.gate_held) && (!attention || ["amber", "red"].includes(p.signal)));
  const lead = (p: ProjectSummary) =>
    p.project_manager ??
    (p.coordinators ? t("progetti.list.coordOnly", { who: p.coordinators }) : t("progetti.list.noPm"));
  // Le colonne vuote per tutti i progetti non si mostrano (verifica di usabilità, P13): sul telefono resta la riga.
  const anyDates = items.some((p) => p.start || p.end);
  const anyNext = items.some((p) => p.next_milestone);
  // «Nuovo progetto» sta qui e in ⌘K (non più nel menu): solo per chi può scrivere.
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = perms.includes("*") || perms.includes("element.write");
  return (
    <>
      <PageHeader
        path={t("progetti.list.path")}
        title={t("progetti.list.title")}
        actions={
          canWrite &&
          !onPrograms &&
          !onMap && (
            <Link to="/progetti/nuovo" className="btn btn-primary no-underline">
              {t("progetti.list.new")}
            </Link>
          )
        }
      />
      {
        <div
          role="tablist"
          aria-label={t("progetti.programmi.tabs")}
          className="flex gap-6 border-b border-hair px-4 pt-1 md:px-7"
        >
          {tabKeys.map((k) => (
            <button
              key={k}
              type="button"
              role="tab"
              id={`prj-tab-${k}`}
              aria-selected={tab === k}
              aria-controls={`prj-panel-${k}`}
              onClick={() => setTab(k)}
              className={`min-h-[44px] cursor-pointer border-0 border-b-2 bg-transparent px-0 pb-2.5 md:min-h-0 ${tab === k ? "border-fg font-semibold text-fg" : "border-transparent text-muted hover:text-fg"}`}
            >
              {k === "progetti"
                ? tn.plural("project", t("progetti.programmi.tabProjects"))
                : k === "programmi"
                  ? tn.plural("program", t("progetti.programmi.tabPrograms"))
                  : t("progetti.passo6.map.tab")}
            </button>
          ))}
        </div>
      }
      {onPrograms && settings.data?.programs_enabled === false && (
        <p className="mx-4 text-muted md:mx-7">{t("progetti.list.archive")}</p>
      )}
      {onPrograms && (
        <ProgramsTab
          canWrite={canWrite && settings.data?.programs_enabled !== false}
          items={programs.data?.items ?? []}
          loaded={!!programs.data}
          error={programs.error}
        />
      )}
      {onMap && (
        <div
          id="prj-panel-semafori"
          role="tabpanel"
          aria-labelledby="prj-tab-semafori"
          className="flex flex-col gap-4 px-4 py-5 md:px-7"
        >
          <PortfolioMap />
        </div>
      )}
      {!onPrograms && !onMap && <MyParts />}
      {!onPrograms && !onMap && (
        <div
          id="prj-panel-progetti"
          role="tabpanel"
          aria-labelledby="prj-tab-progetti"
          className="@container/elenco flex min-w-0 flex-col gap-4 px-4 py-5 md:px-7"
        >
          <div className="ux-project-filter flex flex-wrap items-center gap-x-5 gap-y-1 text-[13px]">
            <input
              type="search"
              value={term}
              onChange={(e) => setTerm(e.target.value)}
              aria-label={t("progetti.list.filter")}
              placeholder={t("progetti.list.filter")}
              className="field w-full min-w-0 sm:w-80"
            />
            <label className="flex min-h-11 items-center gap-2">
              <input type="checkbox" checked={attention} onChange={(e) => setAttention(e.target.checked)} />
              {t("progetti.list.attention")}
            </label>
            <label className="flex min-h-11 items-center gap-2">
              <input type="checkbox" checked={held} onChange={(e) => setHeld(e.target.checked)} />
              {t("progetti.list.heldOnly")}
            </label>
            <label className="flex min-h-11 items-center gap-2">
              <input type="checkbox" checked={closed} onChange={(e) => setClosed(e.target.checked)} />
              {t("progetti.list.includeClosed")}
            </label>
            {q.data && (
              <span className="tabular text-muted" role="status">
                {t("progetti.list.count", { shown: items.length, n: all.length })}
              </span>
            )}
            {(term || attention || held || closed) && (
              <button
                className="touch-44 font-semibold text-accent underline"
                onClick={() => {
                  setTerm("");
                  setAttention(false);
                  setHeld(false);
                  setClosed(false);
                }}
              >
                {t("progetti.list.reset")}
              </button>
            )}
          </div>
          {(page > 0 || q.data?.more) && <p className="m-0 text-sm text-muted">{t("scala.local")}</p>}
          <Pages
            page={page}
            more={!!q.data?.more}
            change={(page) => setPos({ key: stateKey, page })}
            busy={q.isFetching}
          />
          {q.data && items.length === 0 && (page > 0 || !!needle || all.length > 0) && (
            <p role="status">{t("scala.empty")}</p>
          )}
          {q.error && <ErrorNote error={q.error} />}
          {!q.data && !q.error && <Loading className="m-0 text-muted" />}
          {q.data && all.length === 0 && !needle && !page && (
            <EmptyState
              title={t("progetti.list.emptyTitle")}
              text={t("progetti.list.emptyText")}
              action={
                <Link to="/progetti/nuovo" className="btn no-underline">
                  {t("progetti.list.new")}
                </Link>
              }
            />
          )}
          {items.length > 0 && (
            <>
              <table
                className="hidden w-full border-collapse text-[13px] @min-[52rem]/elenco:table"
                aria-label={t("progetti.list.title")}
              >
                <thead>
                  <tr>
                    <th className={th}>{t("progetti.list.project")}</th>
                    <th className={th} title={t("progetti.list.signalHint")}>
                      {t("progetti.list.signal")}
                    </th>
                    <th className={th}>{t("progetti.list.progress")}</th>
                    <th className={th}>{t("progetti.list.coord")}</th>
                    {anyDates && <th className={th}>{t("progetti.list.dates")}</th>}
                    {anyNext && <th className={th}>{t("progetti.list.next")}</th>}
                    <th className={th}>{t("progetti.list.late")}</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((p) => (
                    <tr key={p.id}>
                      <td className={td}>
                        <ItemLink itemKey={p.key} />
                        <TitleLink itemKey={p.key} title={p.title} block />
                        <div className="text-[12px] text-muted">
                          {p.state} · {t("progetti.list.workPackages", { count: p.work_packages })}
                        </div>
                      </td>
                      <td className={td}>
                        {ended(p) ? (
                          <span className="text-muted">{t("progetti.common.none")}</span>
                        ) : (
                          <SignalName value={p.signal} />
                        )}
                        <GatesWaiting p={p} />
                      </td>
                      <td className={`${td} min-w-[120px]`}>
                        <div className="flex items-center gap-2">
                          <ProgressBar percent={p.progress} />
                          <span className="tabular w-9 shrink-0 text-right">{Math.round(p.progress)}%</span>
                        </div>
                      </td>
                      <td className={td}>{lead(p)}</td>
                      {anyDates && <td className={`${td} tabular whitespace-nowrap`}>{dates(p, none)}</td>}
                      {anyNext && (
                        <td className={td}>
                          {p.next_milestone ? (
                            <>
                              <div>{p.next_milestone.title}</div>
                              <div className="tabular text-[12px] text-muted">{date(p.next_milestone.date)}</div>
                            </>
                          ) : (
                            <span className="text-muted">{t("progetti.list.noMilestone")}</span>
                          )}
                        </td>
                      )}
                      <td className={td}>
                        {p.late > 0 ? (
                          <span className="font-semibold text-danger">
                            {t("progetti.list.lateCount", { count: p.late })}
                          </span>
                        ) : (
                          <span className="text-muted">{t("progetti.list.onTime")}</span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <ul
                className="m-0 flex list-none flex-col p-0 @min-[52rem]/elenco:hidden"
                aria-label={t("progetti.list.title")}
              >
                {items.map((p) => (
                  <li
                    key={p.id}
                    className="ux-project-row flex flex-col gap-1.5 [overflow-wrap:anywhere] border-b border-hair py-3"
                  >
                    <div className="flex items-baseline justify-between gap-3">
                      <ItemLink itemKey={p.key} />
                      {ended(p) ? (
                        <span className="text-[12.5px] text-muted">{p.state}</span>
                      ) : (
                        <SignalName value={p.signal} className="text-[12.5px]" />
                      )}
                    </div>
                    <TitleLink itemKey={p.key} title={p.title} />
                    <GatesWaiting p={p} />
                    <div className="flex items-center gap-2">
                      <ProgressBar percent={p.progress} />
                      <span className="tabular w-9 shrink-0 text-right text-[12.5px]">{Math.round(p.progress)}%</span>
                    </div>
                    <span className="text-[12.5px] text-muted">
                      {lead(p)} · <span className="tabular">{dates(p, none)}</span>
                    </span>
                    <span className="text-[12.5px]">
                      {anyNext && (
                        <>
                          {t("progetti.list.next")}:{" "}
                          {p.next_milestone
                            ? `${p.next_milestone.title}, ${date(p.next_milestone.date)}`
                            : t("progetti.list.noMilestone")}
                        </>
                      )}
                      {p.late > 0 && (
                        <span className="ml-2 font-semibold text-danger">
                          {t("progetti.list.lateCount", { count: p.late })}
                        </span>
                      )}
                    </span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
    </>
  );
}

function ProgramsTab({
  canWrite,
  items,
  loaded,
  error,
}: {
  canWrite: boolean;
  items: ProgramSummary[];
  loaded: boolean;
  error: unknown;
}) {
  const t = useT();
  const tn = useTypeNames();
  const nav = useNavigate();
  const qc = useQueryClient();
  const none = t("progetti.common.none");
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const create = useInvioUnico({
    mutationFn: () => projectsApi.createProgram({ title: title.trim(), body_text: body.trim() || undefined }),
    onSuccess: (el) => {
      qc.invalidateQueries({ queryKey: projectKeys.programs });
      nav({ to: "/e/$key", params: { key: el.key } });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (title.trim()) create.mutate();
  };
  const listLabel = tn.plural("program", t("progetti.programmi.title"));
  const newLabel = tn.create("program", t("progetti.programmi.new"));
  const dates = (p: ProgramSummary) =>
    p.start && p.end ? `${date(p.start)} – ${date(p.end)}` : p.end || p.start ? date(p.end ?? p.start) : none;
  const lateCell = (p: ProgramSummary) =>
    p.late > 0 ? (
      <span className="font-semibold text-danger">{t("progetti.programmi.lateCount", { count: p.late })}</span>
    ) : (
      <span className="text-muted">{t("progetti.programmi.onTime")}</span>
    );
  return (
    <div
      id="prj-panel-programmi"
      role="tabpanel"
      aria-labelledby="prj-tab-programmi"
      className="@container/elenco flex min-w-0 flex-col gap-4 px-4 py-5 md:px-7"
    >
      {canWrite && !open && (
        <button type="button" className="btn btn-primary self-start touch-44" onClick={() => setOpen(true)}>
          {newLabel}
        </button>
      )}
      {canWrite && open && (
        <form
          onSubmit={submit}
          aria-label={newLabel}
          className="flex max-w-[640px] flex-col gap-4 border border-hair p-4"
        >
          <div className="flex flex-col gap-1">
            <label className="label text-muted" htmlFor="npg-title">
              {t("progetti.programmi.name")}
            </label>
            <input
              id="npg-title"
              className="field"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              required
              maxLength={200}
              autoFocus
            />
          </div>
          <div className="flex flex-col gap-1">
            <label className="label text-muted" htmlFor="npg-body">
              {t("progetti.programmi.description")}
            </label>
            <textarea
              id="npg-body"
              className="field min-h-[80px]"
              value={body}
              onChange={(e) => setBody(e.target.value)}
            />
          </div>
          <ErrorNote error={create.error} />
          <div className="flex flex-wrap gap-3">
            <button type="submit" className="btn btn-primary touch-44" disabled={create.isPending || !title.trim()}>
              {create.isPending ? t("progetti.programmi.creating") : t("progetti.programmi.create")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
              {t("progetti.programmi.cancel")}
            </button>
          </div>
        </form>
      )}
      {error != null && <ErrorNote error={error} />}
      {!loaded && error == null && <Loading className="m-0 text-muted" />}
      {loaded && items.length === 0 && (
        <EmptyState title={t("progetti.programmi.emptyTitle")} text={t("progetti.programmi.emptyText")} />
      )}
      {items.length > 0 && (
        <>
          <table className="hidden w-full border-collapse text-[13px] @min-[52rem]/elenco:table" aria-label={listLabel}>
            <thead>
              <tr>
                <th className={th}>{t("progetti.programmi.program")}</th>
                <th className={th}>{t("progetti.programmi.signal")}</th>
                <th className={th}>{t("progetti.programmi.progress")}</th>
                <th className={th}>{t("progetti.programmi.dates")}</th>
                <th className={th}>{t("progetti.programmi.next")}</th>
                <th className={th}>{t("progetti.programmi.late")}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((p) => (
                <tr key={p.id}>
                  <td className={td}>
                    <ItemLink itemKey={p.key} />
                    <TitleLink itemKey={p.key} title={p.title} block />
                    <div className="text-[12px] text-muted">
                      {p.state} · {t("progetti.programmi.projects", { count: p.projects })}
                    </div>
                  </td>
                  <td className={td}>
                    <SignalName value={p.signal} />
                  </td>
                  <td className={`${td} min-w-[120px]`}>
                    <div className="flex items-center gap-2">
                      <ProgressBar percent={p.progress} />
                      <span className="tabular w-9 shrink-0 text-right">{Math.round(p.progress)}%</span>
                    </div>
                  </td>
                  <td className={`${td} tabular whitespace-nowrap`}>{dates(p)}</td>
                  <td className={td}>
                    {p.next_milestone ? (
                      <>
                        <div>{p.next_milestone.title}</div>
                        <div className="tabular text-[12px] text-muted">{date(p.next_milestone.date)}</div>
                      </>
                    ) : (
                      <span className="text-muted">{t("progetti.programmi.noMilestone")}</span>
                    )}
                  </td>
                  <td className={td}>{lateCell(p)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <ul className="m-0 flex list-none flex-col p-0 @min-[52rem]/elenco:hidden" aria-label={listLabel}>
            {items.map((p) => (
              <li
                key={p.id}
                className="ux-project-row flex flex-col gap-1.5 [overflow-wrap:anywhere] border-b border-hair py-3"
              >
                <div className="flex items-baseline justify-between gap-3">
                  <ItemLink itemKey={p.key} />
                  <SignalName value={p.signal} className="text-[12.5px]" />
                </div>
                <TitleLink itemKey={p.key} title={p.title} />
                <div className="flex items-center gap-2">
                  <ProgressBar percent={p.progress} />
                  <span className="tabular w-9 shrink-0 text-right text-[12.5px]">{Math.round(p.progress)}%</span>
                </div>
                <span className="text-[12.5px] text-muted">
                  {t("progetti.programmi.projects", { count: p.projects })} ·{" "}
                  <span className="tabular">{dates(p)}</span>
                </span>
                <span className="text-[12.5px]">
                  {t("progetti.programmi.next")}:{" "}
                  {p.next_milestone
                    ? `${p.next_milestone.title}, ${date(p.next_milestone.date)}`
                    : t("progetti.programmi.noMilestone")}
                  {p.late > 0 && (
                    <span className="ml-2 font-semibold text-danger">
                      {t("progetti.programmi.lateCount", { count: p.late })}
                    </span>
                  )}
                </span>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}

const TEMPLATES: SystemTemplate[] = ["agile", "waterfall", "mixed", "contract"];

/** I modelli dell'organizzazione non archiviati, dopo i quattro di sistema (K27): nome e fasi come descrizione. */
export function useOrgPlanTemplates() {
  const q = useQuery({ queryKey: ["plan-templates"], queryFn: () => pianodocApi.templates(), retry: false });
  return (q.data?.items ?? []).filter((x) => !x.system && !x.archived);
}

export function NewProjectPage() {
  const [importing, setImporting] = useState(false);
  const [resume, setResume] = useState(false);
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const meId = useMe().data?.active_tenant?.member_id ?? "";
  const [pm, setPm] = useState("");
  const pmValue = pm || meId;
  const settings = useQuery({
    queryKey: ["project-settings-default"],
    queryFn: () => projectsApi.settings(),
    retry: false,
  });
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [template, setTemplate] = useState<Template>("mixed");
  const orgTemplates = useOrgPlanTemplates();
  const [touched, setTouched] = useState(false);
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  // G27: la scadenza (entro quando deve essere finito), distinta dalla fine prevista.
  const [deadline, setDeadline] = useState("");
  // Il modello predefinito viene dalle impostazioni, finché la persona non ne sceglie uno.
  useEffect(() => {
    if (settings.data && !touched) setTemplate(settings.data.default_template);
  }, [settings.data, touched]);
  const badRange = !!start && !!end && end < start;
  const create = useInvioUnico({
    mutationFn: () =>
      projectsApi.create({
        title: title.trim(),
        body_text: body.trim() || undefined,
        template,
        start: start || undefined,
        end: end || undefined,
        deadline: deadline || undefined,
        manager_id: pmValue || undefined,
      }),
    onSuccess: (el) => {
      qc.invalidateQueries({ queryKey: projectKeys.list });
      nav({ to: "/e/$key", params: { key: el.key } });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (title.trim() && !badRange) create.mutate();
  };
  return (
    <>
      <PageHeader path={t("progetti.new.path")} title={t("progetti.new.title")} />
      <div className="max-w-[980px] px-4 pt-4 md:px-7">
        {!importing && (
          <button
            className="btn mb-2"
            data-testid="toggle-resume"
            aria-pressed={resume}
            onClick={() => setResume(!resume)}
          >
            {t(resume ? "percorsi.normal" : "percorsi.ongoing")}
          </button>
        )}
        {!resume && <BriefEntry project={{ onToggle: setImporting }} />}
      </div>
      {resume && <Avviato />}
      <form
        onSubmit={submit}
        style={importing || resume ? { display: "none" } : undefined}
        className="flex max-w-[640px] flex-col gap-5 px-4 py-5 md:px-7"
      >
        <div className="flex flex-col gap-1">
          <label className="label text-muted" htmlFor="np-title">
            {t("progetti.new.name")}
          </label>
          <input
            id="np-title"
            className="field"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            required
            maxLength={200}
          />
        </div>
        <div className="flex flex-col gap-1">
          <label className="label text-muted" htmlFor="np-body">
            {t("progetti.new.description")}
          </label>
          <textarea
            id="np-body"
            className="field min-h-[96px]"
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
        </div>
        <div className="flex flex-col gap-1">
          <span className="label text-muted">{t("ruoli.create.pm")}</span>
          <EntitySelect
            kind="member"
            value={pmValue}
            aria-label={t("ruoli.create.pm")}
            onChange={(v: string) => setPm(v)}
          />
          <span className="text-[12px] text-muted">{t("ruoli.create.pmHelp")}</span>
        </div>
        <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
          <legend className="label mb-1 p-0 text-muted">{t("progetti.new.template")}</legend>
          <p className="m-0 mb-1 text-[12.5px] text-muted">{t("progetti.new.templateHint")}</p>
          {[
            ...orgTemplates.map((m) => ({
              k: m.key,
              name: m.name,
              hint: m.description || m.phases.map((p) => p.name).join(" · "),
            })),
            ...TEMPLATES.map((k) => ({ k, name: t(`progetti.new.template.${k}`), hint: t(`progetti.new.hint.${k}`) })),
          ].map(({ k, name, hint }) => (
            <label
              key={k}
              className="flex min-h-[44px] cursor-pointer items-start gap-2.5 border-b border-hair py-2 md:min-h-0"
            >
              <input
                type="radio"
                name="template"
                className="mt-1"
                checked={template === k}
                onChange={() => {
                  setTemplate(k);
                  setTouched(true);
                }}
              />
              <span className="flex flex-col">
                <span className="font-semibold">{name}</span>
                <span className="text-[12.5px] text-muted">{hint}</span>
              </span>
            </label>
          ))}
        </fieldset>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="flex flex-col gap-1">
            <label className="label text-muted" htmlFor="np-start">
              {t("progetti.new.start")}
            </label>
            <input
              id="np-start"
              type="date"
              className="field"
              value={start}
              onChange={(e) => setStart(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-1">
            <label className="label text-muted" htmlFor="np-end">
              {t("progetti.new.end")}
            </label>
            <input
              id="np-end"
              type="date"
              className="field"
              value={end}
              onChange={(e) => setEnd(e.target.value)}
              aria-invalid={badRange}
            />
          </div>
        </div>
        {badRange && (
          <p role="alert" className="m-0 text-danger">
            {t("progetti.new.endBeforeStart")}
          </p>
        )}
        <div className="flex flex-col gap-1">
          <label className="label text-muted" htmlFor="np-deadline">
            {t("progetti.scadenza.label")}
          </label>
          <input
            id="np-deadline"
            type="date"
            className="field sm:w-1/2"
            value={deadline}
            onChange={(e) => setDeadline(e.target.value)}
            aria-describedby="np-deadline-help"
          />
          <p id="np-deadline-help" className="m-0 text-[12.5px] text-muted">
            {t("progetti.scadenza.newHelp")}
          </p>
        </div>
        <ErrorNote error={create.error} />
        <div className="flex flex-wrap gap-3">
          <button
            type="submit"
            className="btn btn-primary"
            disabled={create.isPending || !title.trim() || badRange || !pmValue}
          >
            {create.isPending ? t("progetti.new.creating") : t("progetti.new.create")}
          </button>
          <Link to="/progetti" className="btn no-underline">
            {t("progetti.new.cancel")}
          </Link>
        </div>
      </form>
    </>
  );
}

/** Il titolo apre il progetto (o il programma), come la chiave (verifica di usabilità, F24). */
function TitleLink({ itemKey, title, block = false }: { itemKey: string; title: string; block?: boolean }) {
  return (
    <Link
      to="/e/$key"
      params={{ key: itemKey }}
      className={`${block ? "block" : "self-start max-md:py-2"} font-semibold text-fg no-underline hover:text-accent hover:underline`}
    >
      {title}
    </Link>
  );
}

/** L2: sotto il semaforo, i cancelli di fase che aspettano una decisione e da quanti giorni. */
function GatesWaiting({ p }: { p: ProjectSummary }) {
  const t = useT();
  const d = p.gate_waiting_days ?? 0;
  // L12: il semaforo lo calcola il piano; se l'ultimo report inviato dice altro, lo si legge qui.
  const says =
    p.report && ["green", "amber", "red"].includes(p.signal) && p.report !== p.signal ? (p.report as RAG) : null;
  return (
    <>
      {p.gate_held && !p.gates_waiting && <div className="text-[12px] text-flag">{t("progetti.list.gateHeld")}</div>}
      {!!p.gates_waiting && (
        <div className="text-[12px] text-flag" data-testid="cancelli-in-attesa">
          {d > 0
            ? t("progetti.list.gatesWaiting", { count: p.gates_waiting, days: d })
            : t("progetti.list.gatesWaitingToday", { count: p.gates_waiting })}
        </div>
      )}
      {says && (
        <div className="text-[12px] text-muted" data-testid="report-diverso">
          {t("progetti.list.reportSays", { rag: RAG_LABEL[says] })}
        </div>
      )}
    </>
  );
}
