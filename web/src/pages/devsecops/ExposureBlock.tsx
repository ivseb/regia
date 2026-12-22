import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { tr } from "../../i18n/core";
import { call } from "../../api";
import { Pages, useFilteredPages } from "../../components/Pages";
import { Loading, ErrorNote } from "../../components/ui";
import { Sezione } from "./parts";
type Supplier = {
  id: string;
  name: string;
  services: number;
  unknown: number;
  issues: number;
  accepted: number;
  overdue: number;
  kev: number;
};
type Risk = {
  id: string;
  environment_id: string;
  environment: string;
  name: string;
  owner?: string;
  team?: string;
  ref?: string;
  title?: string;
  kev: boolean;
  epss: number | null;
  critical_function: boolean;
  version: string;
  cve?: string;
  package: string;
  severity: string;
  stage: string;
  accepted: boolean;
  until?: string;
  exposure?: string;
  overdue: boolean;
  due_at?: string;
};
type Exposure = {
  installs: number;
  unverified: number;
  total: number;
  accepted: number;
  open: number;
  overdue: number;
  kev: number;
  internet: number;
  items: Risk[];
  suppliers: Supplier[];
};
export function useExposure(status: string, page: number, application = "", origin = "", mine = false, enabled = true) {
  const params = new URLSearchParams({ status, application, origin, mine: mine ? "1" : "", offset: String(25 * page) });
  return useQuery({
    queryKey: ["pannelli", "exposure", params.toString()],
    queryFn: ({ signal }) =>
      call<Exposure>("GET", "/devsecops/vuln/exposure?" + params.toString(), undefined, undefined, signal),
    enabled,
    refetchInterval: 60000,
  });
}
function Suppliers({ rows }: { rows: Supplier[] }) {
  const pg = useFilteredPages(rows, (s) => [s.name], 10);
  return (
    <details className="my-2 border-t border-hair pt-2">
      <summary className="cursor-pointer font-semibold">
        {tr("oversight.suppliers")} · {rows.length}
      </summary>
      <p className="max-w-3xl text-sm text-muted">{tr("oversight.supplierNote")}</p>
      {pg.controls}
      {pg.items.map((s) => (
        <div key={s.id} className="flex flex-wrap gap-x-4 gap-y-1 border-b border-hair py-2 text-sm">
          <strong>{s.name}</strong>
          <span>
            {tr("oversight.serviceCount")} · {s.services}
          </span>
          <span>
            {tr("oversight.unknown")} · {s.unknown}
          </span>
          <span>
            {tr("oversight.allRisk")} · {s.issues}
          </span>
          <span>
            {tr("oversight.residual")} · {s.accepted}
          </span>
          <span>
            {tr("oversight.overdue")} · {s.overdue}
          </span>
          <span>
            {tr("oversight.kev")} · {s.kev}
          </span>
        </div>
      ))}
    </details>
  );
}
export function ExposureBlock({ application = "", origin = "" }: { application?: string; origin?: string }) {
  const [status, filter] = useState(""),
    [page, set] = useState(0),
    [expanded, show] = useState(false);
  const q = useExposure(status, page, application, origin);
  const d = q.data;
  const choices: [string, string, number | undefined][] = [
    ["open", tr("oversight.open"), d?.open],
    ["kev", tr("oversight.kev"), d?.kev],
    ["overdue", tr("oversight.overdue"), d?.overdue],
    ["internet", tr("oversight.internet"), d?.internet],
    ["accepted", tr("oversight.residual"), d?.accepted],
    ["", tr("oversight.allRisk"), d ? d.open + d.accepted : undefined],
  ];
  return (
    <Sezione testid="exposure" title={tr("oversight.exposure")} note={tr("oversight.units")}>
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={2} />}
      {d &&
        (!d.installs ? (
          <p>{tr("oversight.noInstall")}</p>
        ) : (
          <>
            <div className="my-3 flex flex-wrap gap-2">
              {choices.map(([k, label, n]) => (
                <button
                  type="button"
                  className="btn"
                  aria-expanded={expanded && status === k}
                  aria-pressed={expanded && status === k}
                  key={k}
                  onClick={() => {
                    show(!expanded || status !== k);
                    filter(k);
                    set(0);
                  }}
                >
                  {label} · {n}
                </button>
              ))}
            </div>
            <span className={d.unverified ? "text-flag" : "text-muted"}>
              {tr("oversight.rcount")} · {d.unverified} / {d.installs}
            </span>
            {expanded && (
              <div data-testid="exposure-list">
                <p className="text-sm text-muted">{tr("oversight.explain")}</p>
                {!d.total && <p>{tr("oversight.riskNone")}</p>}
                {d.items.map((r) => (
                  <article
                    key={r.id + r.environment_id}
                    className="grid gap-2 border-b border-hair py-3 text-sm [overflow-wrap:anywhere] md:grid-cols-3"
                  >
                    <div className="min-w-0">
                      {r.cve ? (
                        <Link
                          to="/devsecops/vulnerabilities"
                          search={{ view: "cve", cve: r.cve }}
                          className="font-bold"
                        >
                          {r.cve}
                        </Link>
                      ) : null}{" "}
                      {r.package}
                      <div>{[r.title, r.name].filter(Boolean).join(" · ")}</div>
                      <b>
                        {r.environment} · {r.version}
                      </b>
                    </div>
                    <div className="min-w-0">
                      <strong>
                        {[
                          r.kev ? "KEV" : null,
                          r.severity,
                          r.exposure === "internet" ? tr("oversight.internet") : null,
                          r.critical_function ? tr("oversight.impact") : null,
                          r.epss == null ? null : "EPSS " + (100 * r.epss).toFixed(2) + "%",
                        ]
                          .filter(Boolean)
                          .join(" · ")}
                      </strong>
                      {!r.exposure && <div className="text-muted">{tr("oversight.unstamped")}</div>}
                      {["closed", "resolved"].includes(r.stage) && (
                        <div className="text-flag">{tr("oversight.fixCheck")}</div>
                      )}
                    </div>
                    <div className="min-w-0">
                      <b>{r.owner || r.team || tr("oversight.noOwner")}</b>
                      {r.accepted ? (
                        <div>
                          {tr("oversight.expiry")} · {r.until}
                        </div>
                      ) : r.due_at ? (
                        <div className={r.overdue ? "text-danger" : ""}>
                          {tr(r.overdue ? "oversight.overdue" : "oversight.due")} ·{" "}
                          {new Date(r.due_at).toLocaleDateString()}
                        </div>
                      ) : null}
                    </div>
                  </article>
                ))}
                <Pages page={page} change={set} total={d.total} more={d.total > (page + 1) * 25} />
              </div>
            )}
            {d.suppliers.length > 0 && <Suppliers rows={d.suppliers} />}
          </>
        ))}
    </Sezione>
  );
}
