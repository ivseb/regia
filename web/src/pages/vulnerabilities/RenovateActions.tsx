// Le due richieste a Renovate che partono da Regia (DevSecOps; internal/modules/devsecops/ops/ops.go,
// tipo di azione «renovate»): «Cerca aggiornamenti» (Renovate rigira adesso sul repository) e
// «Chiedi la proposta» (per un aggiornamento trovato ma in attesa di approvazione: Renovate apre la
// pull request). Regia non scrive nel repository: avvia il workflow approvato dalla sicurezza e
// è il workflow, col token del repository, ad agire sul cruscotto di Renovate. Lo stato della
// richiesta si vede qui; l'aggiornamento cambia stato al prossimo invio dell'elenco dal CI.
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { ErrorNote, ago } from "../../components/ui";
import { pulsante } from "./vulnOps";
import { opsApi, type RequestInput } from "../../api/vulnOpsApi";
import { SPENTO, UnlockWith, OperationStatus } from "./Operations";

/** «Cerca aggiornamenti» sul servizio (id o nome). `nome`: da mostrare quando nella pagina i servizi sono più d'uno. */
export function SearchUpdates({ servizio, nome }: { servizio: string; nome?: string }) {
  return (
    <ActionRenovate
      target={{ kind: "renovate", service: servizio }}
      etichetta={tr("vulnerabilities.rnv.azione.cerca")}
      prova="cerca-aggiornamenti"
      nome={nome}
    />
  );
}

/** «Chiedi la proposta» per un aggiornamento in attesa di approvazione; per gli altri non c'è nulla. */
export function AskProposal({ aggiornamento }: { aggiornamento: { id: string; state: string; service?: string } }) {
  if (aggiornamento.state !== "pending_approval") return null;
  return (
    <ActionRenovate
      target={{ kind: "renovate", update: aggiornamento.id }}
      etichetta={tr("vulnerabilities.rnv.azione.proposta")}
      prova="chiedi-proposta"
      silentWithoutAction
    />
  );
}

// zittoSenzaAzione: se l'azione non è configurata non lo ripete riga per riga (lo dice già «Cerca aggiornamenti» sul servizio).
function ActionRenovate({
  target,
  etichetta,
  prova,
  silentWithoutAction,
  nome,
}: {
  target: RequestInput;
  etichetta: string;
  prova: string;
  silentWithoutAction?: boolean;
  nome?: string;
}) {
  const qc = useQueryClient();
  const key = ["ops-availability", "renovate", target.service ?? "", target.update ?? ""];
  const av = useQuery({ queryKey: key, queryFn: () => opsApi.availability(target), retry: false });
  const ricarica = () => {
    qc.invalidateQueries({ queryKey: ["ops-availability"] });
    qc.invalidateQueries({ queryKey: ["vuln-ops"] });
  };
  const m = useMutation({ mutationFn: () => opsApi.request(target), onSuccess: ricarica, onError: ricarica });
  const a = av.data;
  if (!a) return <ErrorNote error={av.error} />;
  // Aggiornamento già chiuso: niente da chiedere.
  if (a.state === "closed") return null;
  const p = pulsante(a.state, { withoutActionOff: true });
  if (silentWithoutAction && p.show && !p.enabled && p.reason === "none" && !a.last) return null;
  const last = m.data ?? a.last;
  const attiva = a.running ?? (m.data && (m.data.status === "running" || m.data.status === "checking") ? m.data : null);
  return (
    <span className="flex flex-col gap-1" data-testid={prova} data-stato={a.state}>
      {nome && (p.show || last) && <span className="text-[12.5px] font-semibold [overflow-wrap:anywhere]">{nome}</span>}
      {p.show && p.enabled && (
        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <button
            type="button"
            className="btn px-2 py-0.5 text-[12px]"
            disabled={m.isPending || !!attiva}
            onClick={() => m.mutate()}
          >
            {etichetta}
          </button>
          {m.data?.deduplicated && (
            <span role="status" className="text-[12.5px]">
              {tr("vulnerabilities.op.esito.already", { code: m.data.code })}
            </span>
          )}
          {m.data && !m.data.deduplicated && (
            <span role="status" className="text-[12.5px]">
              {tr("vulnerabilities.op.esito.started", { code: m.data.code })}
            </span>
          )}
        </span>
      )}
      {p.show && !p.enabled && (
        <span
          className="flex min-w-0 flex-wrap items-baseline gap-x-2 text-[12px] text-muted"
          data-testid={`${prova}-spento`}
        >
          {p.reason === "none" ? tr("vulnerabilities.rnv.azione.not_configured") : SPENTO[p.reason]}
          {p.reason === "none" || p.reason === "unapproved" || p.reason === "blocked" || p.reason === "read_only" ? (
            <Link to="/settings/vulnerabilities" search={{ tab: "actions" }} className="text-[12px]">
              {tr("remedies.op.unlock.azioni")}
            </Link>
          ) : (
            <UnlockWith reason={p.reason} />
          )}
        </span>
      )}
      {last && (
        <span className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
          <Link
            to="/devsecops/vulnerabilities"
            search={{ view: "operations", op: last.code }}
            className="font-mono font-semibold"
          >
            {last.code}
          </Link>
          <OperationStatus op={last} />
          <span className="text-muted">{ago(last.updated_at)}</span>
        </span>
      )}
      <ErrorNote error={m.error} />
    </span>
  );
}
