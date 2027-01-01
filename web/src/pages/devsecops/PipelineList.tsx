import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { pipelinesApi, type PipelineCheck } from "../../api/pipelinesApi";
import { polApi } from "../../api/policyApi";
import { Pages } from "../../components/Pages";
import { Loading, ErrorNote } from "../../components/ui";
import { Sezione } from "./parts";

function useRuns(status: string, application: string, q: string, page: number) {
  const filters = { status, application, q, offset: 25 * page };
  return useQuery({
    queryKey: ["pannelli", "pipelines", filters],
    queryFn: ({ signal }) => pipelinesApi.fleet(filters, signal),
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

function Checks({ checks }: { checks: PipelineCheck[] }) {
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
    queryFn: () => pipelinesApi.runs(service, 20 * page),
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

/** Gli ultimi controlli di ogni parte di un'applicazione, con la cronologia. */
export function PipelineList({ application }: { application: string }) {
  const [status, filter] = useState(""),
    [page, set] = useState(0),
    [expanded, expand] = useState(""),
    [input, edit] = useState(""),
    [text, search] = useState("");
  useEffect(() => {
    const t = setTimeout(() => {
      search(input.trim());
      set(0);
    }, 280);
    return () => clearTimeout(t);
  }, [input]);
  const q = useRuns(status, application, text, page);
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
              <h3 className="m-0 mt-1 text-[17px]">{s.name}</h3>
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
