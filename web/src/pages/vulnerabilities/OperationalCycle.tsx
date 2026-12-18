import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { tr } from "../../i18n/core";
import {
  coverage,
  HOUR,
  incomplete,
  sampleDeadline,
  timing,
  type CVEOperations,
  type CVEInstall,
  type CriticalCase,
  type Timing,
} from "../../vulnOperations";
import { dataOra, day } from "./parts";

function Installazione({ i, now, days }: { i: CVEInstall; now: number; days: number }) {
  const state = coverage(i, now, days);
  return (
    <li className="grid min-w-0 gap-1 border-t border-hair py-2 [overflow-wrap:anywhere] md:grid-cols-3 md:gap-4">
      <div>
        {i.application && <span className="block text-muted">{i.application}</span>}
        <b>{i.service}</b> · {i.environment} {i.production && <span className="text-muted">({tr("cveOps.prod")})</span>}
        <span className="block text-muted">
          {i.version} · {tr("cveOps.installed", { at: dataOra(i.since) })}
        </span>
      </div>
      <span className={state === "clear" ? "text-ok" : state === "findings" ? "font-medium" : "font-medium text-flag"}>
        {tr(`cveOps.coverage.${state}`)}
      </span>
      <div>
        {i.reports.map((r) => {
          const delay = Math.round((Date.parse(r.received) - Date.parse(r.at)) / 60_000);
          return (
            <div key={r.scanner}>
              <b>{r.scanner}</b> · {dataOra(r.at)}
              <span className="block text-muted">
                {tr("cveOps.findings", { n: r.findings })} ·{" "}
                {delay < 0 ? tr("cveOps.clock") : tr("cveOps.delay", { n: delay })}
              </span>
              {now - Date.parse(r.at) > 48 * HOUR && <span className="block text-flag">{tr("cveOps.old48")}</span>}
            </div>
          );
        })}
      </div>
    </li>
  );
}

function Caso({ c, now }: { c: CriticalCase; now: number }) {
  const state = timing(c, now);
  return (
    <li className="grid min-w-0 gap-1 border-t border-hair py-2 [overflow-wrap:anywhere] md:grid-cols-3 md:gap-4">
      <div>
        <Link className="font-semibold" to="/devsecops/vulnerabilita" search={{ vista: "cve", cve: c.cve }}>
          {c.cve}
        </Link>
        <span className="block">
          {c.application && <>{c.application} · </>}
          {c.service} · {c.package}
        </span>
        <span className="text-muted">{c.assignee ?? c.team ?? tr("cveOps.unowned")}</span>
      </div>
      <div>
        <b className={state === "late" || state === "missed" ? "text-danger" : state === "soon" ? "text-flag" : ""}>
          {tr(`cveOps.time.${state}`)}
        </b>
        <span className="block">{tr("cveOps.first", { at: dataOra(c.first_seen) })}</span>
        <span className="block">
          {tr("cveOps.sample", { day: dataOra(new Date(sampleDeadline(c.first_seen)).toISOString()) })}
        </span>
        {c.closed_at && <span className="block">{tr("cveOps.closedAt", { day: dataOra(c.closed_at) })}</span>}
      </div>
      <div>
        <span className="block">{c.due_at ? tr("cveOps.sla", { day: dataOra(c.due_at) }) : tr("cveOps.noSla")}</span>
        {c.exception_until && <span className="block">{tr("cveOps.exception", { day: day(c.exception_until) })}</span>}
        <span className={incomplete(c) ? "text-flag" : "text-muted"}>
          {c.production
            ? tr("cveOps.observed", { n: c.evidence, total: c.production, exposed: c.exposed })
            : tr("cveOps.noProd")}
        </span>
      </div>
    </li>
  );
}

const PAGE = 12;
const buckets = ["open", "inTime", "soon", "late", "unknown", "exception", "closed", "met", "missed"] as const;
type Bucket = (typeof buckets)[number];
const isOpen = (s: Timing) => s === "inTime" || s === "soon" || s === "late";

export function OperationalCycle({ data, app }: { data: CVEOperations; app?: string }) {
  const [view, setView] = useState<"installs" | "cases" | null>(null);
  const [bucket, setBucket] = useState<Bucket>("open");
  const [page, setPage] = useState(0);
  const [gaps, setGaps] = useState(false);
  const now = Date.parse(data.as_of);
  const installs = data.installs.filter((i) => !app || i.application_ref === app);
  const withoutProof = installs.filter((i) => !["clear", "findings"].includes(coverage(i, now, data.scan_days)));
  const cases = data.cases.filter((c) => !app || c.application_ref === app);
  const grouped: Record<Bucket, CriticalCase[]> = {
    open: [],
    inTime: [],
    soon: [],
    late: [],
    unknown: [],
    exception: [],
    closed: [],
    met: [],
    missed: [],
  };
  for (const c of cases) {
    const s = timing(c, now);
    grouped[s].push(c);
    if (isOpen(s)) {
      grouped.open.push(c);
      if (incomplete(c)) grouped.unknown.push(c);
    } else if (s !== "exception") grouped.closed.push(c);
  }
  const visible = grouped[bucket];
  const shown = gaps ? withoutProof : installs;
  const total = view === "cases" ? visible.length : shown.length;
  const current = Math.min(page, Math.max(0, Math.ceil(total / PAGE) - 1));
  const first = current * PAGE;
  const toggle = (v: "installs" | "cases") => {
    if (v === "cases" && view !== v && !grouped[bucket].length)
      setBucket(grouped.open.length ? "open" : grouped.closed.length ? "closed" : "exception");
    setView(v === view ? null : v);
    setPage(0);
  };
  if (!installs.length && !cases.length) return <p className="m-0 text-[13px] text-muted">{tr("cveOps.noData")}</p>;
  return (
    <section
      className="min-w-0 rounded-lg border border-hair text-[13.5px]"
      aria-label={tr("cveOps.title")}
      data-testid="cve-operations"
    >
      <div className="grid min-w-0 grid-cols-1 divide-y divide-hair md:grid-cols-2 md:divide-x md:divide-y-0">
        <button
          type="button"
          className="min-w-0 cursor-pointer p-3 text-left hover:bg-sel aria-expanded:bg-sel"
          aria-expanded={view === "installs"}
          onClick={() => toggle("installs")}
        >
          <strong className="block text-[15px] underline">
            {tr("cveOps.installs", { n: installs.length - withoutProof.length, total: installs.length })}
          </strong>
          <span className={withoutProof.length ? "text-flag" : "text-muted"}>
            {tr("cveOps.missing", { n: withoutProof.length })}
          </span>
        </button>
        <button
          type="button"
          className="min-w-0 cursor-pointer p-3 text-left hover:bg-sel aria-expanded:bg-sel"
          aria-expanded={view === "cases"}
          onClick={() => toggle("cases")}
        >
          <strong className="block text-[15px] underline">{tr("cveOps.critical", { n: grouped.open.length })}</strong>
          <span className={grouped.late.length ? "text-danger" : "text-muted"}>
            {tr("cveOps.overview", { soon: grouped.soon.length, late: grouped.late.length })}
          </span>
          <span className="block text-muted">
            {tr("cveOps.history", { n: grouped.met.length, total: grouped.closed.length, days: data.days })}
          </span>
        </button>
      </div>
      {data.truncated && <p className="m-0 px-3 pb-2 text-flag">{tr("cveOps.partial")}</p>}
      {view && (
        <div className="flex flex-col gap-2 border-t border-hair p-3">
          <span className="text-muted">{tr("cveOps.scope", { at: dataOra(data.as_of) })}</span>
          {view === "installs" ? (
            <>
              <p className="m-0 max-w-[105ch]">{tr("cveOps.origin", { days: data.scan_days })}</p>
              <label className="flex min-h-11 items-center gap-2">
                <input
                  type="checkbox"
                  checked={gaps}
                  onChange={(e) => {
                    setGaps(e.target.checked);
                    setPage(0);
                  }}
                />
                {tr("cveOps.onlyGaps")}
              </label>
              <ul className="m-0 list-none p-0">
                {shown.slice(first, first + PAGE).map((i) => (
                  <Installazione key={i.service_id + "|" + i.environment} i={i} now={now} days={data.scan_days} />
                ))}
              </ul>
            </>
          ) : (
            <>
              <p className="m-0 max-w-[105ch]">
                {tr("cveOps.explain", { days: data.days, met: grouped.met.length, total: grouped.closed.length })}
              </p>
              <div className="flex flex-wrap gap-2">
                {buckets.map((b) => (
                  <button
                    key={b}
                    type="button"
                    className={`btn min-h-11 ${bucket === b ? "btn-primary" : ""}`}
                    aria-pressed={bucket === b}
                    onClick={() => {
                      setBucket(b);
                      setPage(0);
                    }}
                  >
                    {tr(`cveOps.time.${b}`)} · {grouped[b].length}
                  </button>
                ))}
              </div>
              <p className="m-0 text-muted">{tr("cveOps.proof", { days: data.scan_days })}</p>
              <ul className="m-0 list-none p-0">
                {visible.slice(first, first + PAGE).map((c) => (
                  <Caso key={c.id} c={c} now={now} />
                ))}
              </ul>
            </>
          )}
          {!total && <span role="status">{tr("pannelli.qa.noneInView")}</span>}
          {total > PAGE && (
            <div className="flex flex-wrap items-center gap-3">
              <button className="btn min-h-11" type="button" disabled={!current} onClick={() => setPage(current - 1)}>
                {tr("cveOps.previous")}
              </button>
              <span role="status" className="tabular">
                {tr("cveOps.rows", { start: first + 1, end: Math.min(total, first + PAGE), total })}
              </span>
              <button
                className="btn min-h-11"
                type="button"
                disabled={first + PAGE >= total}
                onClick={() => setPage(current + 1)}
              >
                {tr("cveOps.next")}
              </button>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
