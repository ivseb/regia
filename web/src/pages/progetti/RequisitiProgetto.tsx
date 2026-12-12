// Scheda «Requisiti» del progetto: i requisiti delle richieste da cui il progetto è nato. Quando è il progetto a
// portare avanti la richiesta, la richiesta non li mostra più: si accettano e si verificano qui.
import { lazy } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { projectKeys, projectsApi } from "../../projectsApi";
import { ErrorNote, Loading } from "../../ui";

const RequirementsSection = lazy(() => import("../Requirements"));

export default function RequisitiProgetto({ refKey }: { refKey: string }) {
  const q = useQuery({ queryKey: projectKeys.overview(refKey), queryFn: () => projectsApi.overview(refKey) });
  if (q.isPending) return <Loading className="text-muted" />;
  if (q.error) return <ErrorNote error={q.error} />;
  const requests = q.data.project.requests.filter((r) => !r.restricted);
  return (
    <div className="flex flex-col gap-8" data-testid="requisiti-progetto">
      {requests.map((r) => (
        <section key={r.id} className="flex min-w-0 flex-col gap-3" data-request={r.key}>
          {requests.length > 1 && (
            <h3 className="m-0 text-[15px] font-bold">
              <Link to="/e/$key" params={{ key: r.key }} className="inline-flex flex-wrap items-baseline gap-x-2 no-underline hover:underline">
                <span className="font-mono text-[12px] font-medium text-accent">{r.key}</span>
                <span className="text-fg">{r.title}</span>
              </Link>
            </h3>
          )}
          <RequirementsSection refKey={r.key} isImpact={false} />
        </section>
      ))}
    </div>
  );
}
