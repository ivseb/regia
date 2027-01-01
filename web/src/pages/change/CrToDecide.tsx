// «Da fare»: la change request da decidere con il suo titolo, il motivo, la scadenza e il budget chiesti e
// che cosa succede se si approva o si respinge. Stesso contenuto del portale
// (PortalDecisions.tsx), qui in un file a parte: se arriva la risposta dell'elenco delle change request del
// progetto si mostra questo, altrimenti resta il riquadro con i dati già dentro la voce («fallback»).
import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { projectsApi } from "../../api/projectsApi";
import { Markdown } from "../../components/markdown";
import { useT } from "../../i18n/react";
import { ChangeScope } from "../projects/ChangeScope";
import { CRProposal } from "../projects/ProjectBaseline";

export function CrToDecide({
  projectKey,
  stage,
  fallback,
}: {
  projectKey: string;
  stage: string;
  fallback: ReactNode;
}) {
  const t = useT();
  const crKey = /\b[A-Z][A-Z0-9]*-\d+\b/.exec(stage)?.[0];
  const list = useQuery({
    queryKey: ["project-change-requests", projectKey],
    queryFn: () => projectsApi.changeRequests(projectKey),
    retry: false,
  });
  const cr = list.data?.items.find((c) => (crKey ? c.key === crKey : c.status === "pending"));
  if (!cr) return <>{fallback}</>;
  return (
    <div className="flex flex-col gap-2 border-l-2 border-hair pl-3 text-[13px]" data-testid="decisione-change">
      <p className="m-0 text-[14px] font-semibold" data-testid="decisione-cr-titolo">
        <span className="font-mono text-[12.5px] text-muted">{cr.key}</span> {cr.title}
      </p>
      {cr.reason && (
        <div className="max-w-2xl">
          <Markdown text={cr.reason} />
        </div>
      )}
      <ChangeScope cr={cr} />
      <CRProposal cr={cr} />
      <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-muted" data-testid="decisione-cr-esito">
        <li>{t("portal.decisioni.cr.ifApprove")}</li>
        <li>{t("portal.decisioni.cr.ifReject")}</li>
      </ul>
    </div>
  );
}
