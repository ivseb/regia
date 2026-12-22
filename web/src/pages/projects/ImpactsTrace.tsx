import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { call } from "../../api";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { type PlanItem } from "../../api/projectsApi";

type Impact = { key: string; id: string; title: string; note: string; included: boolean; packages: string[] };
type Trace = { items: Impact[]; minutes: number; actual: number; estimate: number | null; currency: string };
type Props = { project: string; parts: PlanItem[] };

export function ImpactsTrace(props: Props) {
  const [open, set] = useState(false);
  const t = useT();
  return (
    <details
      onToggle={(e) => set(e.currentTarget.open)}
      data-testid="project-trace"
      className="my-3 min-w-0 border-y border-hair py-2"
    >
      <summary className="cursor-pointer font-semibold text-accent">{t("trace.title")}</summary>
      {open && <Board {...props} />}
    </details>
  );
}
function Board({ project, parts }: Props) {
  const t = useT();
  const qc = useQueryClient();
  const url = `/projects/` + encodeURIComponent(project) + "/impact-links";
  const key = ["project-trace", project];
  const q = useQuery({ queryKey: key, queryFn: () => call<Trace>("GET", url) });
  const attach = useMutation({
    mutationFn: (input: { package: string; impact: string; remove: boolean }) => call<Trace>("PUT", url, input),
    onSuccess: (data) => qc.setQueryData(key, data),
  });
  const locale = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 2 });
  const cost = (n: number) =>
    new Intl.NumberFormat(undefined, { style: "currency", currency: q.data!.currency }).format(n / 100);
  const missing = parts.filter((p) => p.estimate_effort_days == null).length;
  return (
    <div className="mt-3 flex min-w-0 flex-col gap-2 text-[13px]">
      <p className="m-0 max-w-prose text-muted">{t("trace.help")}</p>
      <ErrorNote error={q.error ?? attach.error} />
      {q.data && (
        <>
          <strong>
            {t("trace.work", {
              n: parts.length,
              d: locale(parts.reduce((a, p) => a + (p.estimate_effort_days ?? 0), 0)),
              h: locale(q.data.minutes / 60),
            })}
          </strong>
          {missing > 0 && <span className="text-flag">{t("trace.missing", { n: missing })}</span>}
          <span>
            {t("trace.money", {
              estimate: q.data.estimate === null ? "—" : cost(q.data.estimate),
              actual: cost(q.data.actual),
            })}
          </span>
          {!q.data.items.length && <span>{t("trace.empty")}</span>}
          {q.data.items.map((i) => {
            const linked = parts.filter((p) => p.impact?.id === i.id || i.packages.includes(p.id));
            const other = parts.filter((p) => !linked.includes(p));
            return (
              <section
                key={i.id}
                className="flex min-w-0 flex-col gap-1 border-t border-hair py-2 [overflow-wrap:anywhere]"
              >
                <Link to="/e/$key" params={{ key: i.key }} className="font-semibold">
                  {i.key} · {i.title}
                </Link>
                {!i.included && (
                  <p className="m-0 text-muted">
                    {t("trace.hypothesis")} · {i.note}
                  </p>
                )}
                {i.included && !linked.length && <span className="text-flag">{t("trace.none")}</span>}
                {linked.map((p) => (
                  <div key={p.id} className="flex flex-wrap items-center gap-x-3">
                    <Link to="/e/$key" params={{ key: p.key }}>
                      {p.key} · {p.title}
                    </Link>
                    {p.impact?.id === i.id ? (
                      <span className="text-muted">{t("trace.origin")}</span>
                    ) : (
                      <button
                        type="button"
                        className="btn btn-quiet min-h-11"
                        disabled={attach.isPending}
                        onClick={() => attach.mutate({ package: p.id, impact: i.id, remove: true })}
                      >
                        {t("trace.remove", { key: p.key })}
                      </button>
                    )}
                  </div>
                ))}
                {i.included && other.length > 0 && (
                  <label className="mt-1 flex min-w-0 max-w-md flex-col gap-1">
                    {t("trace.assign")}
                    <Select
                      className="field"
                      disabled={attach.isPending}
                      value=""
                      onChange={(e) => {
                        if (e.target.value) attach.mutate({ package: e.target.value, impact: i.id, remove: false });
                      }}
                    >
                      <option value="">{t("trace.choose")}</option>
                      {other.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.key} · {p.title}
                        </option>
                      ))}
                    </Select>
                  </label>
                )}
              </section>
            );
          })}
        </>
      )}
    </div>
  );
}
