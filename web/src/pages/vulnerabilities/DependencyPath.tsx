// Il percorso di un pacchetto vulnerabile nel servizio: diretta o transitiva, e chi la porta
// (internal/modules/devsecops/deppath.go). Lo dice solo il grafo dello SBOM: senza, il percorso non
// c'è e lo si scrive, con quello che servirebbe. Niente deduzioni.
import { tr } from "../../i18n/core";
import type { DepPath } from "../../vulnApi";
import { ambitoDelPacchetto } from "../../vulnRemedies";

const MOTIVO: Record<string, () => string> = {
  no_sbom: () => tr("remedies.percorso.no_sbom"),
  no_graph: () => tr("remedies.percorso.no_graph"),
  not_reachable: () => tr("remedies.percorso.not_reachable"),
};

export function DependencyPath({ path }: { path: DepPath | null | undefined }) {
  if (!path) return null;
  const ambito = ambitoDelPacchetto(path.scope);
  return (
    <div className="flex min-w-0 flex-col gap-0.5 text-[12.5px]" data-testid="percorso" data-percorso={path.kind}>
      <span className="label text-muted">{tr("remedies.percorso.titolo")}</span>
      {path.kind === "direct" && <span>{tr("remedies.percorso.diretta")}</span>}
      {path.kind === "transitive" && (
        <span className="break-words">
          {tr("remedies.percorso.transitiva")} <span className="font-mono">{path.via.join(" → ")}</span>
        </span>
      )}
      {path.kind === "unknown" && (
        <>
          <span>{(MOTIVO[path.reason ?? ""] ?? MOTIVO.no_graph)()}</span>
          {path.reason !== "not_reachable" && <span className="text-muted">{tr("remedies.percorso.serve")}</span>}
        </>
      )}
      {ambito && (
        <span className="text-muted" data-testid="ambito-sbom">
          {tr(`remedies.ambito.${ambito}`)}
        </span>
      )}
    </div>
  );
}
