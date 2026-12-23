// I riquadri dei rilasci: quelli previsti, quanti ne escono, i giorni in cui non si rilascia.
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { changeCalendarApi } from "../../../api/changeCalendarApi";
import { doraApi } from "../../../api/doraApi";
import { releasesApi, type ReleaseRow } from "../../../api/releasesApi";
import { addDays } from "../../../api/tempoApi";
import { BarRows } from "../../../components/BarRows";
import { environmentName } from "../../../components/environments";
import { TrendLine } from "../../../components/TrendLine";
import { fmt, today } from "../../../lib/calendar";
import { fmtDate, fmtNumber } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import { releaseName, upcoming, withoutKey } from "../../../lib/homeReleases";
import { DateRows, dayOrDash, Figure, Figures, MiniTable, Quiet, TileData } from "./parts";

const ROWS = 6;
/** Quanti giorni avanti si cercano i blocchi dei rilasci. */
const STOP_DAYS = 90;

const month = (iso: string) => fmtDate(iso, { month: "long" });

export const usePlanned = (enabled = true) =>
  useQuery({
    queryKey: ["releases", "planned"],
    queryFn: () => releasesApi.list({ status: "planned", limit: 200 }),
    enabled,
    staleTime: 60_000,
    select: (d) => upcoming(d.items, fmt(today())),
  });

const useRate = () =>
  useQuery({
    queryKey: ["dora", "month", "tenant", "", "application"],
    queryFn: () => doraApi.dashboard({ period: "month", scope: "tenant", compare: "application" }),
    staleTime: 5 * 60_000,
  });

export const ReleaseLink = ({ r }: { r: ReleaseRow }) => (
  <Link to="/releases/$id" params={{ id: r.id }} className="text-accent">
    {releaseName(r)}
  </Link>
);

export function ReleasesNumbers() {
  const t = useT();
  const rate = useRate();
  const metric = (key: string) => rate.data?.metrics.find((m) => m.key === key);
  const out = metric("deploy_frequency");
  const failed = metric("change_failure_rate");
  return (
    <TileData q={usePlanned()}>
      {({ next, late }) => {
        const loose = next.filter((r) => !r.change_number).length;
        const first = next.find((r) => r.planned_for);
        return (
          <Figures>
            <Figure
              label={t("home.n.nextRelease")}
              value={first ? fmtDate(first.planned_for, { day: "numeric", month: "long" }) : t("home.n.noRelease")}
              note={first && releaseName(first)}
            />
            <Figure
              label={t("home.n.planned")}
              value={fmtNumber(next.length + late.length)}
              note={
                late.length > 0
                  ? t("home.n.plannedLate", { count: late.length })
                  : loose > 0
                    ? t("home.n.noChange", { count: loose })
                    : undefined
              }
              tone={late.length > 0 ? "danger" : loose > 0 ? "flag" : undefined}
            />
            {rate.data?.computed && out?.value != null && (
              <Figure
                label={t("home.n.released", { month: month(rate.data.bucket) })}
                value={fmtNumber(out.n)}
                note={t("home.n.releasedNote")}
              />
            )}
            {rate.data?.computed && failed?.value != null && (
              <Figure
                label={t("home.n.failed", { month: month(rate.data.bucket) })}
                value={`${fmtNumber(failed.value, { maximumFractionDigits: 0 })}%`}
                note={t("home.n.failedNote")}
                tone={failed.level === "low" ? "danger" : undefined}
              />
            )}
          </Figures>
        );
      }}
    </TileData>
  );
}

export function ReleasesNext() {
  const t = useT();
  return (
    <TileData q={usePlanned()}>
      {({ next, late }) => {
        const items = [...late, ...next];
        if (items.length === 0) return <Quiet>{t("home.releases.none")}</Quiet>;
        return (
          <>
            <MiniTable
              head={[t("home.col.release"), t("home.col.where"), t("home.col.date")]}
              rows={items.slice(0, ROWS).map((r) => ({
                key: r.id,
                cells: [
                  <ReleaseLink key="l" r={r} />,
                  <span key="w">
                    {r.environment ? environmentName(r.environment) : "–"}
                    <span className={`block text-[13px] ${r.change_number ? "text-muted" : "text-flag"}`}>
                      {r.change_number || t("home.releases.noChange")}
                    </span>
                  </span>,
                  late.includes(r) ? (
                    <span key="d" className="font-semibold text-danger">
                      {t("home.releases.late", { date: dayOrDash(r.planned_for) })}
                    </span>
                  ) : (
                    dayOrDash(r.planned_for)
                  ),
                ],
              }))}
            />
            {items.length > ROWS && (
              <p className="m-0 pt-2 text-[13px] text-muted">
                {t("home.shown", { shown: ROWS, total: items.length })}{" "}
                <Link to="/releases" search={{ list: true, status: "planned" }} className="text-accent underline">
                  {t("home.releases.all")}
                </Link>
              </p>
            )}
          </>
        );
      }}
    </TileData>
  );
}

export function ReleasesRate() {
  const t = useT();
  return (
    <TileData q={useRate()}>
      {(d) => {
        const series = d.metrics.find((m) => m.key === "deploy_frequency")?.series.filter((p) => !p.partial) ?? [];
        if (!d.computed || series.filter((p) => p.value !== null).length < 2)
          return <Quiet>{t("home.releases.noRate")}</Quiet>;
        return (
          <TrendLine
            label={t("home.tile.releases_rate")}
            points={series.map((p) => ({
              key: p.at,
              label: fmtDate(p.at, { month: "long", year: "numeric" }),
              short: fmtDate(p.at, { month: "short" }),
              value: p.value,
            }))}
            format={(v) => t("home.releases.weekly", { n: fmtNumber(v, { maximumFractionDigits: 1 }) })}
            axis={(v) => fmtNumber(v, { maximumFractionDigits: 1 })}
          />
        );
      }}
    </TileData>
  );
}

export function ReleasesStops() {
  const t = useT();
  const from = fmt(today());
  const q = useQuery({
    queryKey: ["change-calendar", from, "home"],
    queryFn: () => changeCalendarApi.calendar(from, addDays(from, STOP_DAYS)),
    staleTime: 5 * 60_000,
  });
  return (
    <TileData q={q}>
      {(d) => {
        const stops = [...d.blackouts].sort((a, b) => a.from.localeCompare(b.from)).slice(0, ROWS);
        if (stops.length === 0) return <Quiet>{t("home.releases.noStops")}</Quiet>;
        return (
          <DateRows
            rows={stops.map((b, i) => ({
              key: b.id ?? `${b.from}-${i}`,
              date: b.from,
              content: b.label,
              note: [
                b.to > b.from && t("home.releases.until", { date: dayOrDash(b.to) }),
                b.environments.map(environmentName).join(", "),
              ]
                .filter(Boolean)
                .join(" · "),
            }))}
          />
        );
      }}
    </TileData>
  );
}

export function ReleasesByApplication() {
  const t = useT();
  return (
    <TileData q={useRate()}>
      {(d) => {
        const apps = [...d.compare].filter((a) => a.deploys > 0).sort((a, b) => b.deploys - a.deploys);
        if (!d.computed || apps.length === 0) return <Quiet>{t("home.releases.noneOut")}</Quiet>;
        return (
          <>
            <p className="m-0 pb-1 text-[13px] text-muted first-letter:uppercase">
              {fmtDate(d.bucket, { month: "long", year: "numeric" })}
            </p>
            <BarRows
              label={t("home.tile.releases_applications")}
              rows={apps
                .slice(0, ROWS)
                .map((a) => ({ key: a.id, label: withoutKey(a.name), value: a.deploys, text: fmtNumber(a.deploys) }))}
            />
          </>
        );
      }}
    </TileData>
  );
}
