// I riquadri del riepilogo: un numero per ogni attività della persona e le scadenze di tutte insieme.
import { useQuery } from "@tanstack/react-query";
import { chartQueryOptions } from "../../../api/chartsApi";
import type { ViewKey } from "../../../api/homeApi";
import { fmt, today } from "../../../lib/calendar";
import { fmtDate, fmtNumber } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import { inTrouble, nextMilestones, ownProjects } from "../../../lib/homeProjects";
import { releaseName } from "../../../lib/homeReleases";
import { Link } from "@tanstack/react-router";
import { DateRows, Figure, Figures, Quiet, type DateRow } from "./parts";
import { useProjects } from "./projects";
import { ReleaseLink, usePlanned } from "./releases";
import { requestChart } from "./requests";
import { useVulnerabilities } from "./security";
import { ErrorNote, Loading } from "../../../components/ui";

const ROWS = 6;

export function OverviewNumbers({ views }: { views: ViewKey[] }) {
  const t = useT();
  const on = (v: ViewKey) => views.includes(v);
  const requests = useQuery({ ...chartQueryOptions(requestChart("count", "month")), enabled: on("requests") });
  const projects = useProjects(on("projects"));
  const releases = usePlanned(on("releases"));
  const vulns = useVulnerabilities(on("security"));
  const own = projects.data && ownProjects(projects.data.projects).items;
  const bad = own?.filter(inTrouble) ?? [];
  const next = releases.data?.next.find((r) => r.planned_for);
  const all = [requests, projects, releases, vulns].filter((q) => q.fetchStatus !== "idle" || !q.isPending);
  if (all.length > 0 && all.every((q) => q.isPending)) return <Loading rows={2} />;
  return (
    <>
      <ErrorNote error={all.find((q) => q.error)?.error} />
      <Figures>
        {requests.data && (
          <Figure
            label={t("home.n.requests")}
            value={fmtNumber(requests.data.count)}
            note={t("home.n.arrived", { count: requests.data.groups.at(-1)?.count ?? 0 })}
          />
        )}
        {own && (
          <Figure
            label={t("home.n.troubleProjects")}
            value={fmtNumber(bad.length)}
            note={own.length > 0 && t("home.n.ofProjects", { count: own.length })}
            tone={bad.some((p) => p.signal === "red") ? "danger" : undefined}
          />
        )}
        {releases.data && (
          <Figure
            label={t("home.n.nextRelease")}
            value={next ? fmtDate(next.planned_for, { day: "numeric", month: "long" }) : t("home.n.noRelease")}
            note={next && releaseName(next)}
          />
        )}
        {vulns.data && (
          <Figure
            label={t("home.n.vulnerabilities")}
            value={fmtNumber(vulns.data.kpis.open)}
            note={t("home.n.overdueToo", { count: vulns.data.kpis.overdue })}
            tone={vulns.data.kpis.overdue > 0 ? "danger" : undefined}
          />
        )}
      </Figures>
    </>
  );
}

/** Le prossime tappe dei progetti e i prossimi rilasci, in un solo elenco per data. */
export function Deadlines({ views }: { views: ViewKey[] }) {
  const t = useT();
  const projects = useProjects(views.includes("projects"));
  const releases = usePlanned(views.includes("releases"));
  if (projects.isLoading || releases.isLoading) return <Loading rows={3} />;
  const error = projects.error ?? releases.error;
  const milestones = projects.data ? nextMilestones(ownProjects(projects.data.projects).items, fmt(today())) : [];
  const rows: DateRow[] = [
    ...milestones.map((m) => ({
      key: m.id,
      date: m.date,
      content: (
        <Link to="/e/$key" params={{ key: m.project.key }} className="text-accent">
          {m.title}
        </Link>
      ),
      note: m.project.title,
    })),
    ...(releases.data?.next ?? []).flatMap((r) =>
      r.planned_for
        ? [{ key: r.id, date: r.planned_for.slice(0, 10), content: <ReleaseLink r={r} />, note: t("home.col.release") }]
        : [],
    ),
  ].sort((a, b) => a.date.localeCompare(b.date));
  if (error && rows.length === 0) return <ErrorNote error={error} />;
  if (rows.length === 0) return <Quiet>{t("home.noDeadlines")}</Quiet>;
  return <DateRows rows={rows.slice(0, ROWS)} />;
}
