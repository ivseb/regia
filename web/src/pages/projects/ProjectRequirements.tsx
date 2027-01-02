// Le matrici di progetto e di richiesta hanno colonne diverse (parti e impatti).
// Si aprono separatamente; le azioni in blocco invece valgono per tutte insieme, così chi coordina le fa una volta sola.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQueries, useQuery } from "@tanstack/react-query";
import { projectKeys, projectsApi } from "../../api/projectsApi";
import { requirementsApi } from "../../api/requirementsApi";
import { useT } from "../../i18n/react";
import { ErrorNote, Loading } from "../../components/ui";
import { BulkRequirements } from "../security/BulkRequirements";
import RequirementsSection, { MATRIX_PAGE } from "../grc/Requirements";

export default function ProjectRequirements({ refKey }: { refKey: string }) {
  const t = useT();
  const [picked, setPicked] = useState("");
  const q = useQuery({ queryKey: projectKeys.overview(refKey), queryFn: () => projectsApi.overview(refKey) });
  const pr = q.data?.project;
  const sources = pr ? [pr, ...pr.requests.filter((r) => !r.restricted)] : [];
  const counts = useQueries({
    queries: sources.map((r) => ({
      queryKey: ["requirements", "matrix", r.key, {}, MATRIX_PAGE],
      queryFn: () => requirementsApi.matrix(r.key, {}, MATRIX_PAGE),
    })),
  });
  if (q.isPending) return <Loading className="text-muted" />;
  if (q.error) return <ErrorNote error={q.error} />;
  const current = sources.find((s) => s.key === picked) ?? sources[0];
  return (
    <div className="flex min-w-0 flex-col gap-4" data-testid="requisiti-progetto">
      {pr && <BulkRequirements refKey={pr.key} columns={counts.flatMap((c) => c.data?.columns ?? [])} withRequests />}
      {sources.length > 1 && (
        <section className="flex flex-col gap-2" aria-label={t("traceability.origine")}>
          {counts.some((q) => q.isError) ? (
            <span className="text-flag">{t("traceability.unavailable")}</span>
          ) : (
            counts.every((q) => q.data) && (
              <strong className="tabular">
                {t("traceability.totale", { n: counts.reduce((sum, q) => sum + (q.data?.total_rows ?? 0), 0) })}
              </strong>
            )
          )}
          <div className="flex flex-wrap gap-2">
            {sources.map((s, i) => (
              <button
                key={s.key}
                type="button"
                className={s === current ? "btn btn-primary" : "btn"}
                aria-pressed={s === current}
                onClick={() => setPicked(s.key)}
              >
                {t(i ? "traceability.richiesta" : "traceability.progetto")} {s.key} ·{" "}
                {counts[i].data?.total_rows ?? "…"}
              </button>
            ))}
          </div>
          <Link to="/e/$key" params={{ key: current.key }} className="break-words text-accent">
            {current.title}
          </Link>
          <p className="m-0 text-[12.5px] text-muted">{t("traceability.ambito")}</p>
        </section>
      )}
      <section key={current.key} data-request={current.key} className="min-w-0">
        <RequirementsSection refKey={current.key} isImpact={false} bulk={false} />
      </section>
    </div>
  );
}
