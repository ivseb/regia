// I riquadri dei progetti: quelli di cui chi guarda è project manager, o tutti quelli che vede se non ne guida.
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { projectKeys, projectsApi, type Portfolio, type PortfolioProject } from "../../../api/projectsApi";
import { reportApi } from "../../../api/reportApi";
import { BarRows } from "../../../components/BarRows";
import { fmt, today } from "../../../lib/calendar";
import { fmtDate, fmtNumber } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import { bySignal, inTrouble, nextMilestones, ownProjects } from "../../../lib/homeProjects";
import { SignalMark } from "../../projects/shared";
import { DateRows, dayOrDash, Figure, Figures, MiniTable, Quiet, TileData } from "./parts";

const ROWS = 6;

export const useProjects = (enabled = true) =>
  useQuery({
    queryKey: projectKeys.portfolio(false),
    queryFn: () => projectsApi.portfolio(false),
    enabled,
    staleTime: 60_000,
  });

const link = (p: { key: string; title: string }) => (
  <Link to="/e/$key" params={{ key: p.key }} className="text-accent">
    {p.title}
  </Link>
);

/** Il semaforo con il primo motivo scritto: «Una milestone è in ritardo», non solo un colore. */
function Status({ p }: { p: PortfolioProject }) {
  const t = useT();
  const text = p.reasons.length > 0 ? `projects.overview.reason.${p.reasons[0]}` : `projects.common.signal.${p.signal}`;
  return (
    <span className="flex items-baseline gap-2">
      <SignalMark value={p.signal} />
      <span>{t(text as "projects.common.signal.green")}</span>
    </span>
  );
}

function Shown({ d, shown, total }: { d: Portfolio; shown: number; total: number }) {
  const t = useT();
  const { mine } = ownProjects(d.projects);
  return (
    <p className="m-0 pt-2 text-[13px] text-muted">
      {mine && `${t("home.projects.mine")} `}
      {shown < total && `${t("home.shown", { shown, total })} `}
      <Link to="/projects" className="text-accent underline">
        {t("home.projects.all")}
      </Link>
    </p>
  );
}

export function ProjectsNumbers() {
  const t = useT();
  return (
    <TileData q={useProjects()}>
      {(d) => {
        const { items, mine } = ownProjects(d.projects);
        const bad = items.filter(inTrouble);
        const next = nextMilestones(items, fmt(today()))[0];
        const late = items.reduce((n, p) => n + p.late, 0);
        return (
          <Figures>
            <Figure label={t(mine ? "home.n.myProjects" : "home.n.projects")} value={fmtNumber(items.length)} />
            <Figure
              label={t("home.n.trouble")}
              value={fmtNumber(bad.length)}
              note={
                bad.length > 0 ? t("home.n.red", { count: bad.filter((p) => p.signal === "red").length }) : undefined
              }
              tone={bad.some((p) => p.signal === "red") ? "danger" : undefined}
            />
            {next && (
              <Figure
                label={t("home.n.nextMilestone")}
                value={fmtDate(next.date, { day: "numeric", month: "long" })}
                note={`${next.project.title}: ${next.title}`}
              />
            )}
            <Figure
              label={t("home.n.late")}
              value={fmtNumber(late)}
              note={t("home.n.lateNote")}
              tone={late > 0 ? "flag" : undefined}
            />
          </Figures>
        );
      }}
    </TileData>
  );
}

export function ProjectsList({ trouble }: { trouble?: boolean }) {
  const t = useT();
  return (
    <TileData q={useProjects()}>
      {(d) => {
        const own = ownProjects(d.projects).items;
        const items = [...(trouble ? own.filter(inTrouble) : own)].sort(bySignal);
        if (items.length === 0) return <Quiet>{t(trouble ? "home.projects.fine" : "home.projects.none")}</Quiet>;
        return (
          <>
            <MiniTable
              head={[t("home.col.project"), t(trouble ? "home.col.wrong" : "home.col.status"), t("home.col.end")]}
              rows={items.slice(0, ROWS).map((p) => ({
                key: p.id,
                cells: [link(p), <Status key="s" p={p} />, dayOrDash(p.end)],
              }))}
            />
            <Shown d={d} shown={Math.min(items.length, ROWS)} total={items.length} />
          </>
        );
      }}
    </TileData>
  );
}

export function ProjectsSpent() {
  const t = useT();
  return (
    <TileData q={useProjects()}>
      {(d) => {
        const rows = ownProjects(d.projects)
          .items.flatMap((p) =>
            p.budget?.consumption_pct == null ? [] : [{ p, pct: Math.round(p.budget.consumption_pct) }],
          )
          .sort((a, b) => b.pct - a.pct);
        if (rows.length === 0) return <Quiet>{t("home.projects.noBudget")}</Quiet>;
        return (
          <BarRows
            scale={100}
            label={t("home.tile.projects_spent")}
            rows={rows.slice(0, ROWS).map(({ p, pct }) => ({
              key: p.id,
              label: p.title,
              value: pct,
              text: `${fmtNumber(pct)}%`,
              tone: pct > 100 ? "danger" : undefined,
            }))}
          />
        );
      }}
    </TileData>
  );
}

export function ProjectsMilestones() {
  const t = useT();
  return (
    <TileData q={useProjects()}>
      {(d) => {
        const next = nextMilestones(ownProjects(d.projects).items, fmt(today())).slice(0, ROWS);
        if (next.length === 0) return <Quiet>{t("home.projects.noMilestones")}</Quiet>;
        return (
          <DateRows rows={next.map((m) => ({ key: m.id, date: m.date, content: m.title, note: link(m.project) }))} />
        );
      }}
    </TileData>
  );
}

export function TeamLoad() {
  const t = useT();
  const q = useQuery({ queryKey: ["dashboard", {}], queryFn: () => reportApi.dashboard({}), staleTime: 60_000 });
  return (
    <TileData q={q}>
      {(d) => {
        const teams = d.team_load.filter((x) => x.capacity_days > 0);
        if (teams.length === 0) return <Quiet>{t("home.projects.noLoad")}</Quiet>;
        const pct = (x: (typeof teams)[number]) => Math.round((100 * x.load_days) / x.capacity_days);
        return (
          <>
            <BarRows
              scale={100}
              label={t("home.tile.projects_load")}
              rows={[...teams]
                .sort((a, b) => pct(b) - pct(a))
                .slice(0, ROWS)
                .map((x) => ({
                  key: x.team,
                  label: x.team,
                  value: pct(x),
                  text: `${fmtNumber(pct(x))}%`,
                  tone: pct(x) > 100 ? "danger" : undefined,
                }))}
            />
            <p className="m-0 pt-2 text-[13px] text-muted">
              {t("home.projects.loadNote", { from: dayOrDash(d.load_from), to: dayOrDash(d.load_to) })}
            </p>
          </>
        );
      }}
    </TileData>
  );
}
