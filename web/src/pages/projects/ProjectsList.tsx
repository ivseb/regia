import { useHeaderScope } from "../programs/ScopePicker";
import { Pages } from "../../components/Pages";
import { SortPicker, SortTh } from "../../components/sorting";
import { sortDir } from "../../lib/sorting";
import { validateProjectsSearch } from "../../routeSearch";
import { AlreadyStarted } from "./AlreadyStarted";
// Elenco dei progetti (/projects) e «Nuovo progetto» (/projects/new).
import { BriefEntry } from "../brief/BriefEntry";
import { RAG_LABEL, type RAG } from "../../api/reportApi";
import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader, useMe } from "../../shell";
import { EntitySelect } from "../../components/select";
import { EmptyState } from "../../components/emptyState";
import { ErrorNote, Loading, date, useSingleSubmission } from "../../components/ui";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import { plandocApi } from "../../api/docplanApi";
import {
  projectKeys,
  projectsApi,
  type ProgramSummary,
  type ProjectSummary,
  type SystemTemplate,
  type Template,
} from "../../api/projectsApi";
import { useTypeNames } from "../../api/typesApi";
import { useT } from "../../i18n/react";
import { ItemLink, ProgressBar, SignalName } from "./shared";
import { PortfolioMap } from "./PortfolioMap";
import { MyParts } from "./PartDashboard";
import { useDebounced } from "../../lib/useDebounced";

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

const PAGE_SIZE = 25;

export function ProjectsPage() {
  const t = useT();
  const tn = useTypeNames();
  // Quando il modulo è spento, lo storico resta raggiungibile con «Anche i chiusi».
  const [closed, setClosed] = useState(false);
  const [term, setTerm] = useState("");
  const [held, setHeld] = useState(false);
  const [attention, setAttention] = useState(false);
  // Passo 6: la scheda «Semafori» (mappa del portafoglio) c'è sempre.
  // «Stato dei progetti» dalla graduatoria apre /projects#rag.
  const [tab, setTab] = useState<"projects" | "programs" | "rag">(() =>
    window.location.hash === "#rag" ? "rag" : "projects",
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
  const onPrograms = withPrograms && tab === "programs";
  const onMap = tab === "rag";
  const tabKeys = withPrograms ? (["projects", "programs", "rag"] as const) : (["projects", "rag"] as const);
  // Si parte dai soli aperti; con «anche i chiusi» l'elenco include i progetti completati o annullati.
  const needle = useDebounced(term.trim(), 240);
  const { filter: program } = useHeaderScope(useMe().data?.active_tenant?.member_id ?? "");
  const sort = validateProjectsSearch(useSearch({ strict: false })).sort;
  const navigate = useNavigate();
  const sorting = {
    sort,
    onSort: (sort: string | undefined) =>
      void navigate({ to: "/projects", search: { sort }, replace: true, resetScroll: false }),
  };
  const stateKey = JSON.stringify([closed, needle, program, attention, held, sort]);
  const [pos, setPos] = useState({ key: "", page: 0 });
  const page = pos.key === stateKey ? pos.page : 0;
  const q = useQuery({
    queryKey: [...projectKeys.list, closed, needle, page, program, attention, held, sort],
    queryFn: () =>
      projectsApi.list({
        closed,
        q: needle,
        program,
        attention,
        held,
        sort,
        offset: page * PAGE_SIZE,
        limit: PAGE_SIZE,
      }),
    enabled: !onPrograms && !onMap,
    placeholderData: keepPreviousData,
  });
  const none = t("projects.list.noDates");
  const items = q.data?.items ?? [];
  // Senza progetti non c'è niente da cercare: dei filtri resta solo quello che può farne comparire altri.
  const nothing = !!q.data && items.length === 0 && !needle && !page && !attention && !held;
  const lead = (p: ProjectSummary) =>
    p.project_manager ??
    (p.coordinators ? t("projects.list.coordOnly", { who: p.coordinators }) : t("projects.list.noPm"));
  // Le colonne vuote per tutti i progetti non si mostrano: sul telefono resta la riga.
  // Quella per cui si è ordinato resta, altrimenti non si potrebbe più togliere l'ordine.
  const anyDates = !!sortDir(sort, "dates") || items.some((p) => p.start || p.end);
  const anyNext = !!sortDir(sort, "next") || items.some((p) => p.next_milestone);
  // «Nuovo progetto» sta qui e in ⌘K (non più nel menu): solo per chi può scrivere.
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = perms.includes("*") || perms.includes("element.write");
  return (
    <>
      <PageHeader
        path={t("projects.list.path")}
        title={t("projects.list.title")}
        actions={
          canWrite &&
          !onPrograms &&
          !onMap && (
            <Link to="/projects/new" className="btn btn-primary no-underline">
              {t("projects.list.new")}
            </Link>
          )
        }
      />
      {
        <div
          role="tablist"
          aria-label={t("projects.programmi.tabs")}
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
              {k === "projects"
                ? tn.plural("project", t("projects.programmi.tabProjects"))
                : k === "programs"
                  ? tn.plural("program", t("projects.programmi.tabPrograms"))
                  : t("projects.passo6.map.tab")}
            </button>
          ))}
        </div>
      }
      {onPrograms && settings.data?.programs_enabled === false && (
        <p className="mx-4 text-muted md:mx-7">{t("projects.list.archive")}</p>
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
          id="prj-panel-rag"
          role="tabpanel"
          aria-labelledby="prj-tab-rag"
          className="flex flex-col gap-4 px-4 py-5 md:px-7"
        >
          <PortfolioMap />
        </div>
      )}
      {!onPrograms && !onMap && <MyParts />}
      {!onPrograms && !onMap && (
        <div
          id="prj-panel-projects"
          role="tabpanel"
          aria-labelledby="prj-tab-projects"
          className="@container/elenco flex min-w-0 flex-col gap-4 px-4 py-5 md:px-7"
        >
          <div className="ux-project-filter flex flex-wrap items-center gap-x-5 gap-y-1 text-[13px]">
            {!nothing && (
              <>
                <input
                  type="search"
                  value={term}
                  onChange={(e) => setTerm(e.target.value)}
                  aria-label={t("projects.list.filter")}
                  placeholder={t("projects.list.filter")}
                  className="field w-full min-w-0 sm:w-80"
                />
                <label className="flex min-h-11 items-center gap-2">
                  <input type="checkbox" checked={attention} onChange={(e) => setAttention(e.target.checked)} />
                  {t("projects.list.attention")}
                </label>
                <label className="flex min-h-11 items-center gap-2">
                  <input type="checkbox" checked={held} onChange={(e) => setHeld(e.target.checked)} />
                  {t("projects.list.heldOnly")}
                </label>
              </>
            )}
            <label className="flex min-h-11 items-center gap-2">
              <input type="checkbox" checked={closed} onChange={(e) => setClosed(e.target.checked)} />
              {t("projects.list.includeClosed")}
            </label>
            {q.data && !nothing && (
              <span className="tabular text-muted" role="status">
                {t("projects.list.count", { count: q.data.total })}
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
                {t("projects.list.reset")}
              </button>
            )}
          </div>
          <Pages
            page={page}
            more={!!q.data?.more}
            change={(page) => setPos({ key: stateKey, page })}
            busy={q.isFetching}
          />
          {q.data && items.length === 0 && !nothing && <p role="status">{t("scale.empty")}</p>}
          {q.error && <ErrorNote error={q.error} />}
          {!q.data && !q.error && <Loading className="m-0 text-muted" />}
          {nothing && (
            <EmptyState
              title={t("projects.list.emptyTitle")}
              text={t("projects.list.emptyText")}
              action={
                <Link to="/projects/new" className="btn no-underline">
                  {t("projects.list.new")}
                </Link>
              }
            />
          )}
          {items.length > 0 && (
            <>
              <table
                className="hidden w-full border-collapse text-[13px] @min-[52rem]/elenco:table"
                aria-label={t("projects.list.title")}
              >
                <thead>
                  <tr>
                    <SortTh {...sorting} field="title" label={t("projects.list.project")} className={th} />
                    <SortTh
                      {...sorting}
                      field="signal"
                      label={t("projects.list.signal")}
                      first="desc"
                      hint={t("projects.list.signalHint")}
                      className={th}
                    />
                    <SortTh {...sorting} field="progress" label={t("projects.list.progress")} className={th} />
                    <SortTh {...sorting} field="lead" label={t("projects.list.coord")} className={th} />
                    {anyDates && <SortTh {...sorting} field="dates" label={t("projects.list.dates")} className={th} />}
                    {anyNext && <SortTh {...sorting} field="next" label={t("projects.list.next")} className={th} />}
                    <SortTh {...sorting} field="late" label={t("projects.list.late")} first="desc" className={th} />
                  </tr>
                </thead>
                <tbody>
                  {items.map((p) => (
                    <tr key={p.id}>
                      <td className={td}>
                        <ItemLink itemKey={p.key} />
                        <TitleLink itemKey={p.key} title={p.title} block />
                        <div className="text-[12px] text-muted">
                          {p.state} · {t("projects.list.workPackages", { count: p.work_packages })}
                        </div>
                      </td>
                      <td className={td}>
                        {ended(p) ? (
                          <span className="text-muted">{t("projects.common.none")}</span>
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
                            <span className="text-muted">{t("projects.list.noMilestone")}</span>
                          )}
                        </td>
                      )}
                      <td className={td}>
                        {p.late > 0 ? (
                          <span className="font-semibold text-danger">
                            {t("projects.list.lateCount", { count: p.late })}
                          </span>
                        ) : (
                          <span className="text-muted">{t("projects.list.onTime")}</span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <SortPicker
                {...sorting}
                className="@min-[52rem]/elenco:hidden"
                options={[
                  { field: "title", label: t("projects.list.project") },
                  { field: "signal", label: t("projects.list.signal"), first: "desc" },
                  { field: "progress", label: t("projects.list.progress") },
                  { field: "lead", label: t("projects.list.coord") },
                  { field: "dates", label: t("projects.list.dates") },
                  { field: "next", label: t("projects.list.next") },
                  { field: "late", label: t("projects.list.late"), first: "desc" },
                ]}
              />
              <ul
                className="m-0 flex list-none flex-col p-0 @min-[52rem]/elenco:hidden"
                aria-label={t("projects.list.title")}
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
                          {t("projects.list.next")}:{" "}
                          {p.next_milestone
                            ? `${p.next_milestone.title}, ${date(p.next_milestone.date)}`
                            : t("projects.list.noMilestone")}
                        </>
                      )}
                      {p.late > 0 && (
                        <span className="ml-2 font-semibold text-danger">
                          {t("projects.list.lateCount", { count: p.late })}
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
  const none = t("projects.common.none");
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const unit = useOwnerUnit();
  const create = useSingleSubmission({
    mutationFn: () =>
      projectsApi.createProgram({ title: title.trim(), body_text: body.trim() || undefined, unit_id: unit.unitId }),
    onSuccess: (el) => {
      qc.invalidateQueries({ queryKey: projectKeys.programs });
      nav({ to: "/e/$key", params: { key: el.key } });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (title.trim()) create.mutate();
  };
  const listLabel = tn.plural("program", t("projects.programmi.title"));
  const newLabel = tn.create("program", t("projects.programmi.new"));
  const dates = (p: ProgramSummary) =>
    p.start && p.end ? `${date(p.start)} – ${date(p.end)}` : p.end || p.start ? date(p.end ?? p.start) : none;
  const lateCell = (p: ProgramSummary) =>
    p.late > 0 ? (
      <span className="font-semibold text-danger">{t("projects.programmi.lateCount", { count: p.late })}</span>
    ) : (
      <span className="text-muted">{t("projects.programmi.onTime")}</span>
    );
  return (
    <div
      id="prj-panel-programs"
      role="tabpanel"
      aria-labelledby="prj-tab-programs"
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
              {t("projects.programmi.name")}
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
              {t("projects.programmi.description")}
            </label>
            <textarea
              id="npg-body"
              className="field min-h-[80px]"
              value={body}
              onChange={(e) => setBody(e.target.value)}
            />
          </div>
          <OwnerUnitField unit={unit} />
          <ErrorNote error={create.error} />
          <div className="flex flex-wrap gap-3">
            <button type="submit" className="btn btn-primary touch-44" disabled={create.isPending || !title.trim()}>
              {create.isPending ? t("projects.programmi.creating") : t("projects.programmi.create")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
              {t("projects.programmi.cancel")}
            </button>
          </div>
        </form>
      )}
      {error != null && <ErrorNote error={error} />}
      {!loaded && error == null && <Loading className="m-0 text-muted" />}
      {loaded && items.length === 0 && (
        <EmptyState title={t("projects.programmi.emptyTitle")} text={t("projects.programmi.emptyText")} />
      )}
      {items.length > 0 && (
        <>
          <table className="hidden w-full border-collapse text-[13px] @min-[52rem]/elenco:table" aria-label={listLabel}>
            <thead>
              <tr>
                <th className={th}>{t("projects.programmi.program")}</th>
                <th className={th}>{t("projects.programmi.signal")}</th>
                <th className={th}>{t("projects.programmi.progress")}</th>
                <th className={th}>{t("projects.programmi.dates")}</th>
                <th className={th}>{t("projects.programmi.next")}</th>
                <th className={th}>{t("projects.programmi.late")}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((p) => (
                <tr key={p.id}>
                  <td className={td}>
                    <ItemLink itemKey={p.key} />
                    <TitleLink itemKey={p.key} title={p.title} block />
                    <div className="text-[12px] text-muted">
                      {p.state} · {t("projects.programmi.projects", { count: p.projects })}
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
                      <span className="text-muted">{t("projects.programmi.noMilestone")}</span>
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
                  {t("projects.programmi.projects", { count: p.projects })} ·{" "}
                  <span className="tabular">{dates(p)}</span>
                </span>
                <span className="text-[12.5px]">
                  {t("projects.programmi.next")}:{" "}
                  {p.next_milestone
                    ? `${p.next_milestone.title}, ${date(p.next_milestone.date)}`
                    : t("projects.programmi.noMilestone")}
                  {p.late > 0 && (
                    <span className="ml-2 font-semibold text-danger">
                      {t("projects.programmi.lateCount", { count: p.late })}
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

/** I modelli dell'organizzazione non archiviati, dopo i quattro di sistema: nome e fasi come descrizione. */
export function useOrgPlanTemplates() {
  const q = useQuery({ queryKey: ["plan-templates"], queryFn: () => plandocApi.templates(), retry: false });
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
  const unit = useOwnerUnit();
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
  // la scadenza (entro quando deve essere finito), distinta dalla fine prevista.
  const [deadline, setDeadline] = useState("");
  // Il modello predefinito viene dalle impostazioni, finché la persona non ne sceglie uno.
  useEffect(() => {
    if (settings.data && !touched) setTemplate(settings.data.default_template);
  }, [settings.data, touched]);
  const badRange = !!start && !!end && end < start;
  const create = useSingleSubmission({
    mutationFn: () =>
      projectsApi.create({
        title: title.trim(),
        body_text: body.trim() || undefined,
        template,
        start: start || undefined,
        end: end || undefined,
        deadline: deadline || undefined,
        manager_id: pmValue || undefined,
        unit_id: unit.unitId,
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
      <PageHeader path={t("projects.new.path")} title={t("projects.new.title")} />
      <div className="max-w-[980px] px-4 pt-4 md:px-7">
        {!importing && (
          <button
            className="btn mb-2"
            data-testid="toggle-resume"
            aria-pressed={resume}
            onClick={() => setResume(!resume)}
          >
            {t(resume ? "requestPaths.normal" : "requestPaths.ongoing")}
          </button>
        )}
        {!resume && <BriefEntry project={{ onToggle: setImporting }} />}
      </div>
      {resume && <AlreadyStarted />}
      <form
        onSubmit={submit}
        style={importing || resume ? { display: "none" } : undefined}
        className="flex max-w-[640px] flex-col gap-5 px-4 py-5 md:px-7"
      >
        <div className="flex flex-col gap-1">
          <label className="label text-muted" htmlFor="np-title">
            {t("projects.new.name")}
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
            {t("projects.new.description")}
          </label>
          <textarea
            id="np-body"
            className="field min-h-[96px]"
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
        </div>
        <div className="flex flex-col gap-1">
          <span className="label text-muted">{t("roles.create.pm")}</span>
          <EntitySelect
            kind="member"
            value={pmValue}
            aria-label={t("roles.create.pm")}
            onChange={(v: string) => setPm(v)}
          />
          <span className="text-[12px] text-muted">{t("roles.create.pmHelp")}</span>
        </div>
        <OwnerUnitField unit={unit} />
        <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
          <legend className="label mb-1 p-0 text-muted">{t("projects.new.template")}</legend>
          <p className="m-0 mb-1 text-[12.5px] text-muted">{t("projects.new.templateHint")}</p>
          {[
            ...orgTemplates.map((m) => ({
              k: m.key,
              name: m.name,
              hint: m.description || m.phases.map((p) => p.name).join(" · "),
            })),
            ...TEMPLATES.map((k) => ({ k, name: t(`projects.new.template.${k}`), hint: t(`projects.new.hint.${k}`) })),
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
              {t("projects.new.start")}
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
              {t("projects.new.end")}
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
            {t("projects.new.endBeforeStart")}
          </p>
        )}
        <div className="flex flex-col gap-1">
          <label className="label text-muted" htmlFor="np-deadline">
            {t("projects.scadenza.label")}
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
            {t("projects.scadenza.newHelp")}
          </p>
        </div>
        <ErrorNote error={create.error} />
        <div className="flex flex-wrap gap-3">
          <button
            type="submit"
            className="btn btn-primary"
            disabled={create.isPending || !title.trim() || badRange || !pmValue}
          >
            {create.isPending ? t("projects.new.creating") : t("projects.new.create")}
          </button>
          <Link to="/projects" className="btn no-underline">
            {t("projects.new.cancel")}
          </Link>
        </div>
      </form>
    </>
  );
}

/** Il titolo apre il progetto (o il programma), come la chiave. */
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

/** sotto il semaforo, i cancelli di fase che aspettano una decisione e da quanti giorni. */
function GatesWaiting({ p }: { p: ProjectSummary }) {
  const t = useT();
  const d = p.gate_waiting_days ?? 0;
  // il semaforo lo calcola il piano; se l'ultimo report inviato dice altro, lo si legge qui.
  const says =
    p.report && ["green", "amber", "red"].includes(p.signal) && p.report !== p.signal ? (p.report as RAG) : null;
  return (
    <>
      {p.gate_held && !p.gates_waiting && <div className="text-[12px] text-flag">{t("projects.list.gateHeld")}</div>}
      {!!p.gates_waiting && (
        <div className="text-[12px] text-flag" data-testid="cancelli-in-attesa">
          {d > 0
            ? t("projects.list.gatesWaiting", { count: p.gates_waiting, days: d })
            : t("projects.list.gatesWaitingToday", { count: p.gates_waiting })}
        </div>
      )}
      {says && (
        <div className="text-[12px] text-muted" data-testid="report-diverso">
          {t("projects.list.reportSays", { rag: RAG_LABEL[says] })}
        </div>
      )}
    </>
  );
}
