import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { tr } from "../../i18n/core";
import { useMe } from "../../shell";
import { reads } from "../../reads";
import { call } from "../../api";
import { gateApi } from "../../gateApi";
import { polApi } from "../../policyApi";
import { pathVisible } from "../../modules";
import { Pages } from "../../components/Pages";
import { Loading, ErrorNote } from "../../ui";
import { Pannello, Sezione } from "./parts";
import { useExposure } from "./ExposureBlock";

type Check = {
  name: string;
  mode: string;
  outcome: string;
  stage?: string;
  duration_ms?: number;
  url?: string;
  skip?: { by: string; reason?: string };
};
type Run = {
  id: string;
  commit: string;
  ref: string;
  at: string;
  url?: string;
  verdict: string;
  checks: Check[];
  duration_ms?: number;
};
type Service = {
  id: string;
  ref?: string;
  name: string;
  title?: string;
  team?: string;
  branch?: string;
  status: string;
  commit?: string;
  at?: string;
  checks: Check[];
  url?: string;
  runs: number;
  failed: number;
  retries: number;
  duration_ms: number | null;
  recovery_seconds: number | null;
  version?: string;
  environment?: string;
  started_at?: string;
};
type Fleet = {
  total: number;
  items: Service[];
  fleet: number;
  failed: number;
  active: number;
  passed: number;
  unknown: number;
};

function useFleet(status: string, mine: boolean, application = "", q = "", page = 0) {
  const params = new URLSearchParams({ status, mine: mine ? "1" : "", application, q, offset: String(25 * page) });
  return useQuery({
    queryKey: ["pannelli", "pipelines", params.toString()],
    queryFn: ({ signal }) =>
      call<Fleet>("GET", "/devsecops/pipelines?" + params.toString(), undefined, undefined, signal),
    refetchInterval: 60000,
  });
}
export function duration(seconds: number | null | undefined) {
  if (seconds == null) return "—";
  if (seconds >= 3600)
    return (seconds / 3600).toLocaleString(undefined, { maximumFractionDigits: 1 }) + " " + tr("oversight.h");
  if (seconds >= 60) return Math.round(seconds / 60) + " " + tr("oversight.min");
  return Math.round(seconds * 10) / 10 + " " + tr("oversight.s");
}
function state(key: string) {
  const names: Record<string, string> = {
    passed: tr("oversight.passed"),
    failed: tr("oversight.failed"),
    running: tr("oversight.running"),
    queued: tr("oversight.queued"),
    stale: tr("oversight.stale"),
    future: tr("oversight.future"),
    missing: tr("oversight.missing"),
    skipped: tr("oversight.skipped"),
    not_run: tr("oversight.not_run"),
  };
  return (
    <b className={key === "failed" ? "text-danger" : key === "passed" ? "text-ok" : "text-flag"}>{names[key] ?? key}</b>
  );
}
function Source({ url }: { url?: string }) {
  return url && /^https?:\/\//i.test(url) ? (
    <a href={url} target="_blank" rel="noopener noreferrer">
      {tr("oversight.source")}
    </a>
  ) : null;
}
function Checks({ checks }: { checks: Check[] }) {
  return (
    <ul className="m-0 list-none p-0 text-[13px]">
      {!checks?.length ? (
        <li className="text-muted">{tr("oversight.noreport")}</li>
      ) : (
        checks.map((c, i) => (
          <li className="flex flex-wrap items-baseline gap-x-2 py-0.5" key={i}>
            <span>{[c.stage, c.name].filter(Boolean).join(" · ")}</span>
            {state(c.outcome)}{" "}
            <span className="text-muted">
              {c.mode} {c.duration_ms ? duration(c.duration_ms / 1000) : null}
            </span>
            {c.skip && <strong className="text-flag">{[c.skip.by, c.skip.reason].filter(Boolean).join(" · ")}</strong>}{" "}
            <Source url={c.url} />
          </li>
        ))
      )}
    </ul>
  );
}
function History({ service }: { service: string }) {
  const [page, set] = useState(0);
  const q = useQuery({
    queryKey: ["pannelli", "runs", service, page],
    queryFn: () =>
      call<{ total: number; items: Run[] }>(
        "GET",
        "/devsecops/pipelines?service=" + encodeURIComponent(service) + "&offset=" + 20 * page,
      ),
    refetchInterval: 60000,
  });
  return (
    <div data-testid="pipeline-history" className="border-l-2 border-rule pl-3">
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={2} />}
      {q.data?.total === 0 && <p>{tr("oversight.nothing")}</p>}
      {q.data?.items.map((r) => (
        <div key={r.id} className="border-b border-hair py-2">
          <div className="flex flex-wrap items-center gap-x-3">
            {state(r.verdict)}
            {new Date(r.at).toLocaleString()}{" "}
            <code>
              {r.ref} · {r.commit?.slice(0, 10)}
            </code>
            {r.duration_ms ? duration(r.duration_ms / 1000) : null} <Source url={r.url} />
          </div>
          <Checks checks={r.checks} />
        </div>
      ))}
      {q.data && (
        <Pages size={20} page={page} change={set} total={q.data.total} more={q.data.total > (page + 1) * 20} />
      )}
    </div>
  );
}
export function PipelineList({ application = "" }: { application?: string }) {
  const [mine, setMine] = useState(false),
    [status, filter] = useState(""),
    [page, set] = useState(0),
    [expanded, expand] = useState(""),
    [input, edit] = useState(""),
    [text, search] = useState("");
  const me = useMe().data;
  useEffect(() => {
    const t = setTimeout(() => {
      search(input.trim());
      set(0);
    }, 280);
    return () => clearTimeout(t);
  }, [input]);
  const q = useFleet(status, mine, application, text, page);
  const d = q.data;
  const policy = useQuery({
    queryKey: ["pol-adherence"],
    queryFn: polApi.adherence,
    enabled: !!expanded,
    retry: false,
  });
  const expected = policy.data?.configured
    ? policy.data.applications
        .flatMap((a) => a.services)
        .find((s) => s.id === expanded)
        ?.controls.filter((c) => c.status === "missing" || c.status === "weaker")
    : [];
  const filters: [string, string, number | undefined][] = [
    ["", tr("oversight.all"), d?.fleet],
    ["failed", tr("oversight.failed"), d?.failed],
    ["active", tr("oversight.running"), d?.active],
    ["unknown", tr("oversight.unknown"), d?.unknown],
    ["passed", tr("oversight.passed"), d?.passed],
  ];
  return (
    <Sezione title={tr("oversight.last")} note={tr("oversight.pipeHelp")} testid="pipeline-list">
      <div className="flex flex-wrap items-center gap-2 py-3">
        {filters.map(([k, label, n]) => (
          <button
            type="button"
            className={status === k ? "btn bg-sel font-bold" : "btn"}
            key={k}
            aria-pressed={status === k}
            onClick={() => {
              filter(k);
              set(0);
            }}
          >
            {label} · {n ?? "—"}
          </button>
        ))}
        {!application && (
          <label className="inline-flex items-center gap-2">
            <input
              type="checkbox"
              checked={mine}
              onChange={(e) => {
                setMine(e.target.checked);
                set(0);
              }}
            />
            {tr("oversight.mine")}
          </label>
        )}
        <input
          type="search"
          className="field max-w-sm"
          aria-label={tr("oversight.scope")}
          placeholder={tr("oversight.scope")}
          value={input}
          onChange={(e) => edit(e.target.value)}
        />
      </div>
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={3} />}
      {d?.total === 0 && <p>{tr("oversight.nothing")}</p>}
      {d?.items.map((s) => (
        <article
          key={s.id}
          data-testid="pipeline-service"
          className="min-w-0 border-b border-hair py-4 [overflow-wrap:anywhere]"
        >
          <div className="grid min-w-0 gap-4 md:grid-cols-3">
            <div className="min-w-0">
              {state(s.status)}
              <h3 className="m-0 mt-1 text-[17px]">
                {!application && s.ref && pathVisible(me, "/devsecops/applicazioni/" + s.ref) ? (
                  <Link to="/devsecops/applicazioni/$key" params={{ key: s.ref }}>
                    {s.name}
                  </Link>
                ) : (
                  s.name
                )}
              </h3>
              <div>{[s.title, s.team].filter(Boolean).join(" · ")}</div>
              <div className="text-[13px] text-muted">{s.at && new Date(s.at).toLocaleString()}</div>
              <code className="text-[13px]">{[s.branch, s.commit?.slice(0, 10)].filter(Boolean).join(" · ")}</code>{" "}
              <Source url={s.url} />
            </div>
            <div className="min-w-0">
              <strong>{tr("oversight.check")}</strong>
              <Checks checks={s.checks} />
            </div>
            <div className="min-w-0 text-[13px]">
              <b>
                {tr("oversight.runs")} · {s.runs}
              </b>
              <div>
                {tr("oversight.failed")} · {s.failed} / {s.runs}
              </div>
              <div>
                {tr("oversight.time")} · {duration(s.duration_ms === null ? null : s.duration_ms / 1000)}
              </div>
              <div>
                {tr("oversight.retry")} · {s.retries}
              </div>
              <div>
                {tr("oversight.recovery")} · {duration(s.recovery_seconds)}
              </div>
              {s.version && (
                <div className="mt-2 text-muted">
                  {tr("oversight.prod")} · <b>{s.version}</b> {s.environment}{" "}
                  {s.started_at && new Date(s.started_at).toLocaleDateString()}
                </div>
              )}
            </div>
          </div>
          {!!s.runs || s.at ? (
            <button
              type="button"
              className="btn mt-2"
              aria-expanded={expanded === s.id}
              onClick={() => expand(expanded === s.id ? "" : s.id)}
            >
              {tr("oversight.history")}
            </button>
          ) : null}
          {expanded === s.id && (
            <div className="pt-3">
              <p className="text-muted">{tr("oversight.meaning")}</p>
              <ErrorNote error={policy.error} />
              {!!expected?.length && (
                <p className="text-flag">
                  {tr("oversight.required")} · {expected.map((c) => c.name).join(", ")}
                </p>
              )}
              <History key={s.id} service={s.id} />
            </div>
          )}
        </article>
      ))}
      {d && <Pages page={page} change={set} total={d.total} more={d.total > (page + 1) * 25} />}
    </Sezione>
  );
}
export function PipelinesPage() {
  const me = useMe().data;
  return (
    <Pannello
      title={tr("oversight.pipeline")}
      testid="pannello-pipeline"
      actions={
        <Link className="btn" to="/devsecops/metriche">
          {tr("oversight.metric")}
        </Link>
      }
    >
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <span className="text-muted">{tr("oversight.passedHelp")}</span>
        {pathVisible(me, "/configurazione/collegamenti") && (
          <Link to="/configurazione/collegamenti">{tr("oversight.guide")}</Link>
        )}
        {me?.active_tenant?.permissions.some((x) => x === "*" || x === "tenant.admin" || x === "devsecops.admin") && (
          <Link to="/configurazione/devsecops/politica" search={{ tab: "aderenza" }}>
            {tr("oversight.policy")}
          </Link>
        )}
      </div>
      <PipelineList />
    </Pannello>
  );
}
export function Priorita({ mine }: { mine: boolean }) {
  const me = useMe().data;
  const canVuln = reads(me?.active_tenant?.permissions ?? [], "vuln.read"),
    gate = pathVisible(me, "/devsecops/gate");
  const f = useFleet("", mine);
  const v = useExposure("", 0, "", "", mine, canVuln);
  const g = useQuery({
    queryKey: ["pannelli", "gate-summary"],
    queryFn: () => gateApi.decisions({ offset: 0, limit: 1 }),
    enabled: gate,
    refetchInterval: 60000,
  });
  const style =
    "flex min-w-0 grow basis-52 flex-col border-l-2 border-rule py-1 pl-3 text-fg no-underline hover:bg-sel";
  return (
    <section aria-label={tr("oversight.work")} data-testid="presidio" className="flex flex-wrap gap-4">
      <Link to="/devsecops/pipeline" className={style}>
        <strong>{tr("oversight.failedService")}</strong>
        <b className="text-[24px] tabular">{f.data?.failed ?? "—"}</b>
        <span className="text-muted">
          {tr("oversight.unknown")} · {f.data?.unknown ?? "—"}
        </span>
      </Link>
      {canVuln && (
        <Link to="/devsecops/vulnerabilita" className={style}>
          <strong>{tr("oversight.open")}</strong>
          <b className="text-[24px] tabular">{v.data?.open ?? "—"}</b>
          <span className="text-muted">
            {tr("oversight.residual")} · {v.data?.accepted ?? "—"}
          </span>
        </Link>
      )}
      {gate && (
        <Link to="/devsecops/gate" className={style}>
          <strong>{tr("oversight.blocked")}</strong>
          <b className="text-[24px] tabular">{g.data?.page?.blocks ?? "—"}</b>
          <span className="text-muted">{tr(mine ? "oversight.gateNote" : "oversight.gate")}</span>
        </Link>
      )}
      <ErrorNote error={f.error || v.error || g.error} />
    </section>
  );
}

export function DependencyPath({ application, canVuln }: { application: string; canVuln: boolean }) {
  const me = useMe().data;
  const [expanded, set] = useState(false);
  const risk = useExposure("", 0, application, "", false, canVuln);
  return (
    <div data-testid="journey-links" className="flex min-w-0 flex-col gap-3">
      <div className="flex flex-wrap items-center gap-3">
        {pathVisible(me, "/devsecops/pipeline") && (
          <button type="button" className="btn" onClick={() => set(!expanded)} aria-expanded={expanded}>
            {tr("oversight.historyBtn")}
          </button>
        )}
        {canVuln && (
          <Link to="/devsecops/vulnerabilita" search={{ app: application }}>
            {tr("oversight.appRisk")} · {risk.data?.installs ? risk.data.open : "—"}
          </Link>
        )}
        {pathVisible(me, "/devsecops/gate") && (
          <Link to="/e/$key" params={{ key: application }} search={{ scheda: "gate" }}>
            {tr("oversight.gate")}
          </Link>
        )}
        {pathVisible(me, "/devsecops/metriche") && (
          <Link to="/devsecops/metriche" search={{ ambito: "application", soggetto: application }}>
            {tr("oversight.metric")}
          </Link>
        )}
      </div>
      <ErrorNote error={risk.error} />
      {expanded && <PipelineList application={application} />}
    </div>
  );
}
export function Delivery({ application = "", team = "" }: { application?: string; team?: string }) {
  const q = useQuery({
    queryKey: ["pannelli", "delivery", application, team],
    queryFn: () =>
      call<{
        successful: number;
        episodes: number;
        reworked: number;
        pending: number;
        recovery_seconds: number | null;
      }>("GET", "/devsecops/delivery-summary?" + new URLSearchParams({ application, team }).toString()),
  });
  const d = q.data;
  const rows = d
    ? [
        [
          tr("oversight.rework"),
          d.successful
            ? d.reworked + " / " + d.successful + " · " + ((100 * d.reworked) / d.successful).toFixed(1) + "%"
            : "—",
        ],
        [tr("oversight.episodes"), d.episodes],
        [tr("oversight.pending"), d.pending],
        [tr("oversight.restore"), duration(d.recovery_seconds)],
      ]
    : [];
  return (
    <Sezione title={tr("oversight.delivery")} testid="delivery-summary">
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={2} />}
      <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {rows.map(([label, value]) => (
          <div key={label} className="min-w-0 border-l-2 border-rule pl-3">
            <dt>{label}</dt>
            <dd className="m-0 text-xl font-bold tabular">{value}</dd>
          </div>
        ))}
      </dl>
      <p className="m-0 max-w-[105ch] text-sm text-muted">
        {tr("oversight.method")} {tr("oversight.reworkNote")}
      </p>
    </Sezione>
  );
}
