// Governo dei progetti (/projects/oversight): quali progetti guardare, chi aspetta chi, dove il processo non è stato seguito e i
// tempi dei team. La usa chi coordina tutti i progetti; chi verifica legge e basta.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { oversightApi, oversightKeys, type Overview } from "../../api/oversightApi";
import { ConfirmStep } from "../../components/ConfirmStep";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { oversightRoute } from "../../router";
import { PageHeader, useMe } from "../../shell";
import { ProjectsTab } from "./ProjectsTab";
import { SkippedTab } from "./SkippedTab";
import { TimesTab } from "./TimesTab";
import { WaitsTab } from "./WaitsTab";
import { narrow, options, summaryText, type Narrowed } from "./words";

export type OversightTab = "projects" | "waits" | "skipped" | "times";
export type OversightSearch = { tab?: Exclude<OversightTab, "projects">; project?: string; pm?: string; unit?: string };

export function OversightPage() {
  const t = useT();
  const search = oversightRoute.useSearch();
  const go = useNavigate();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canConfigure = ["*", "process.admin", "tenant.admin"].some((p) => perms.includes(p));
  const q = useQuery({ queryKey: oversightKeys.all, queryFn: oversightApi.overview });
  const change = (next: OversightSearch) =>
    void go({ to: "/projects/oversight", search: { ...search, ...next }, replace: true });
  const o = q.data && narrow(q.data, search.pm ?? "", search.unit ?? "");
  // Senza progetti aperti restano soltanto i tempi, che guardano indietro.
  const tab: OversightTab = q.data?.projects.length === 0 ? "times" : (search.tab ?? "projects");
  return (
    <>
      <PageHeader path={t("projects.oversight.path")} title={t("projects.oversight.title")} />
      <div className="flex min-w-0 flex-col gap-5 px-4 pb-12 md:px-7">
        {q.isLoading && <Loading />}
        <ErrorNote error={q.error} />
        {q.data && o && (
          <>
            <div className="flex flex-wrap items-end justify-between gap-x-7 gap-y-4">
              <div className="flex min-w-0 flex-[1_1_460px] flex-col gap-1">
                <p aria-live="polite" className="m-0 max-w-[72ch]" data-testid="governo-sintesi">
                  {summary(t, q.data, o, tab)}
                </p>
                {q.data.can_mark && q.data.projects.length > 0 && tab !== "times" && <TakePoint />}
              </div>
              {tab !== "times" && <Filters all={q.data} search={search} onChange={change} />}
            </div>
            <Tabs o={o} tab={tab} onChange={(x) => change({ tab: x === "projects" ? undefined : x })} />
            <Current o={o} tab={tab} search={search} change={change} canConfigure={canConfigure} />
          </>
        )}
      </div>
    </>
  );
}

function summary(t: ReturnType<typeof useT>, all: Overview, o: Overview, tab: OversightTab): string {
  if (!all.projects.length) return t("projects.oversight.summary.empty");
  return tab === "times" ? t("projects.oversight.summary.times") : summaryText(t, o.projects, o.since);
}

function Current({
  o,
  tab,
  search,
  change,
  canConfigure,
}: {
  o: Narrowed;
  tab: OversightTab;
  search: OversightSearch;
  change: (s: OversightSearch) => void;
  canConfigure: boolean;
}) {
  const names = new Map(o.projects.map((p) => [p.id, p]));
  switch (tab) {
    case "waits":
      return <WaitsTab scope={o.scope} waits={o.waits} names={names} canAct={o.can_act} />;
    case "skipped":
      return <SkippedTab o={o} names={names} onOpen={(id) => change({ tab: undefined, project: id })} />;
    case "times":
      return <TimesTab canConfigure={canConfigure} />;
    default:
      return (
        <ProjectsTab
          scope={o.scope}
          projects={o.projects}
          open={search.project ?? ""}
          onOpen={(id) => change({ project: id || undefined })}
        />
      );
  }
}

function Tabs({ o, tab, onChange }: { o: Overview; tab: OversightTab; onChange: (x: OversightTab) => void }) {
  const t = useT();
  if (!o.projects.length && tab === "times") return null;
  const counts = {
    projects: o.projects.filter((p) => p.state !== "ok").length,
    waits: o.waits.filter((w) => w.late > 0).length,
    skipped: o.skips.filter((s) => !s.read_at).length + o.missing.length,
  };
  return (
    <div role="group" aria-label={t("projects.oversight.tabs")} className="flex flex-wrap gap-x-7 border-b border-hair">
      {(["projects", "waits", "skipped", "times"] as const).map((k) => (
        <button
          key={k}
          type="button"
          aria-pressed={tab === k}
          onClick={() => onChange(k)}
          className={`min-h-11 border-0 border-b-[3px] bg-transparent py-2 text-[15px] font-semibold ${tab === k ? "border-accent text-fg" : "border-transparent text-muted hover:text-fg"}`}
        >
          {t(`projects.oversight.tab.${k}`)}{" "}
          {k !== "times" && (
            <span className="font-normal text-muted">
              {k === "waits" ? t("projects.oversight.tab.late", { count: counts.waits }) : counts[k]}
            </span>
          )}
        </button>
      ))}
    </div>
  );
}

/** I due filtri: ciascuno compare quando c'è davvero qualcosa da scegliere. */
function Filters({
  all,
  search,
  onChange,
}: {
  all: Overview;
  search: OversightSearch;
  onChange: (s: OversightSearch) => void;
}) {
  const t = useT();
  const lists = [
    ["pm", t("projects.oversight.filter.pm"), options(all.projects, (p) => p.coordinators)],
    ["unit", t("projects.oversight.filter.unit"), options(all.projects, (p) => p.departments)],
  ] as const;
  return (
    <div className="flex flex-wrap gap-3">
      {lists
        .filter(([key, , list]) => list.length > 1 || search[key])
        .map(([key, label, list]) => (
          <label key={key} className="flex min-w-0 flex-col gap-1">
            <span className="text-[12.5px] text-muted">{label}</span>
            <Select value={search[key] ?? ""} onChange={(e) => onChange({ [key]: e.target.value || undefined })}>
              <option value="">{t("projects.oversight.filter.all")}</option>
              {list.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
            </Select>
          </label>
        ))}
    </div>
  );
}

/** Segna com'è la situazione adesso: dalla prossima volta la pagina dice che cosa è cambiato. */
function TakePoint() {
  const t = useT();
  const qc = useQueryClient();
  const take = useMutation({
    mutationFn: oversightApi.takePoint,
    onSuccess: () => qc.invalidateQueries({ queryKey: oversightKeys.all }),
  });
  return (
    <div className="flex flex-col gap-1">
      <ConfirmStep
        link
        label={t("projects.oversight.point.label")}
        question={t("projects.oversight.point.question")}
        confirmLabel={t("projects.oversight.point.confirm")}
        disabled={take.isPending}
        onConfirm={() => take.mutate()}
        className="self-start"
        testId="segna-riunione"
      />
      <ErrorNote error={take.error} />
    </div>
  );
}
