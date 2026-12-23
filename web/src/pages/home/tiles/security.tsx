// I riquadri della sicurezza: che cosa correggere per primo, come cambiano le aperte, quali eccezioni scadono.
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { postureApi } from "../../../api/postureApi";
import { SEV_NAME, vulnApi } from "../../../api/vulnApi";
import { TrendLine } from "../../../components/TrendLine";
import { fmtDate, fmtNumber } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import type { ChartSpec } from "../../../lib/charts";
import { DateRows, Figure, Figures, MiniTable, Quiet, TileData } from "./parts";

const ROWS = 5;

export const vulnerabilityChart: ChartSpec = {
  source: "vulnerabilities",
  measure: "count",
  by: "application",
  form: "bars",
};

export const useVulnerabilities = (enabled = true) =>
  useQuery({
    queryKey: ["vuln", "dashboard", {}],
    queryFn: () => vulnApi.dashboard({}),
    enabled,
    staleTime: 60_000,
  });

export function SecurityNumbers() {
  const t = useT();
  return (
    <TileData q={useVulnerabilities()}>
      {({ kpis: k }) => (
        <Figures>
          <Figure
            label={t("home.n.critical")}
            value={fmtNumber(k.critical_open)}
            note={k.kev_open ? t("home.n.exploited", { count: k.kev_open }) : undefined}
            tone="danger"
          />
          <Figure
            label={t("home.n.overdue")}
            value={fmtNumber(k.overdue)}
            note={t("home.n.ofOpen", { count: k.open })}
            tone={k.overdue > 0 ? "danger" : undefined}
          />
          <Figure
            label={t("home.n.soon")}
            value={fmtNumber(k.soon)}
            note={t("home.n.soonNote", { count: k.soon_days })}
          />
          <Figure label={t("home.n.fixed")} value={fmtNumber(k.resolved_30d)} note={t("home.n.fixedNote")} />
        </Figures>
      )}
    </TileData>
  );
}

export function SecurityFirst() {
  const t = useT();
  // Senza un ordine chiesto l'elenco parte da ciò che scade prima, poi dalle più gravi.
  const q = useQuery({
    queryKey: ["vuln", "items", "home"],
    queryFn: () => vulnApi.items({ severity: "critical,high", limit: ROWS }),
    staleTime: 60_000,
  });
  return (
    <TileData q={q}>
      {(d) =>
        d.items.length === 0 ? (
          <Quiet>{t("home.security.fine")}</Quiet>
        ) : (
          <MiniTable
            head={[t("home.col.vulnerability"), t("charts.by.application"), t("home.col.due")]}
            rows={d.items.map((v) => ({
              key: v.id,
              cells: [
                <Link
                  key="v"
                  to="/devsecops/vulnerabilities"
                  search={{ view: "list", q: v.cve || v.package || undefined }}
                  className="text-accent"
                >
                  {v.cve || v.description || v.package}
                </Link>,
                <span key="a">
                  {v.application ?? t("charts.none.application")}
                  <span className="block text-[13px] text-muted">{SEV_NAME[v.severity] ?? v.severity}</span>
                </span>,
                v.due_at ? (
                  <span key="d" className={v.overdue ? "font-semibold text-danger" : ""}>
                    {v.overdue && `${t("home.security.late")} `}
                    {fmtDate(v.due_at, { day: "numeric", month: "short" })}
                  </span>
                ) : (
                  "–"
                ),
              ],
            }))}
          />
        )
      }
    </TileData>
  );
}

export function SecurityTrend() {
  const t = useT();
  return (
    <TileData q={useVulnerabilities()}>
      {(d) =>
        d.trend.length < 2 ? (
          <Quiet>{t("home.security.noTrend")}</Quiet>
        ) : (
          <>
            <TrendLine
              label={t("home.tile.security_trend")}
              points={d.trend.map((p) => ({
                key: p.at,
                label: fmtDate(p.at, { day: "numeric", month: "long" }),
                short: fmtDate(p.at, { day: "numeric", month: "short" }),
                value: p.open,
              }))}
              format={(v) => t("charts.count.vulnerabilities", { count: v })}
              axis={(v) => fmtNumber(v)}
            />
            {/* Il numero di oggi può superare quelle da correggere: qui restano anche i rischi accettati. */}
            <p className="m-0 text-[13px] text-muted">{t("home.security.trendNote")}</p>
          </>
        )
      }
    </TileData>
  );
}

export function SecurityExceptions() {
  const t = useT();
  const q = useQuery({ queryKey: ["posture", {}], queryFn: () => postureApi.get({}), staleTime: 60_000 });
  return (
    <TileData q={q}>
      {(d) => {
        const active = d.waivers.filter((w) => !w.pending).sort((a, b) => a.until.localeCompare(b.until));
        if (active.length === 0) return <Quiet>{t("home.security.noExceptions")}</Quiet>;
        return (
          <>
            <DateRows
              rows={active.slice(0, ROWS).map((w) => ({
                key: w.id,
                date: w.until,
                content: (
                  <>
                    <b className="font-semibold">{w.application.title}</b>: {w.reason}
                  </>
                ),
                note: w.cves.slice(0, 3).join(", "),
              }))}
            />
            <Link to="/devsecops/posture" search={{ open: "expiring" }} className="text-[13px] text-accent">
              {t("home.security.exceptions")}
            </Link>
          </>
        );
      }}
    </TileData>
  );
}
