// «Elimina» per gli elementi di catalogo rimasti (verifica di usabilità, F20): applicazioni,
// asset logici, rischi, controlli e fornitori ICT creati per errore o doppi dopo un import.
// Si elimina solo ciò che non ha storia (GET /elements/{ref}/deletion dice cosa la impedisce);
// il resto si chiude con il suo processo. internal/api/elimina_elementi.go.
import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { call, type ElementDetail } from "../api";
import { ErrorNote, useInvioUnico } from "../ui";
import { tr } from "../i18n/core";
import type { Key } from "../i18n/core";

type DeletionCheck = { allowed: boolean; can_delete: boolean; blockers: { code: string; count: number }[]; relations: number };

const q = encodeURIComponent;

/** L'elenco di provenienza di ogni tipo eliminabile (internal/api/elimina_elementi.go, deletablePerm). */
function elencoDi(type: string | undefined) {
  switch (type) {
    case "application":
      return { to: "/architettura", search: { tab: "applicazioni" } } as const;
    case "logical_asset":
      return { to: "/architettura", search: { tab: "asset" } } as const;
    case "risk":
      return { to: "/rischi", search: { tab: "rischi" } } as const;
    case "ict_provider":
      return { to: "/rischi", search: { tab: "fornitori" } } as const;
    case "control":
      return { to: "/conformita", search: { tab: "controlli" } } as const;
    default:
      return { to: "/" } as const;
  }
}

export default function EliminaElemento({ refKey }: { refKey: string }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [confirm, setConfirm] = useState(false);
  const check = useQuery({ queryKey: ["element-deletion", refKey], queryFn: () => call<DeletionCheck>("GET", `/elements/${q(refKey)}/deletion`) });
  const del = useInvioUnico({
    mutationFn: () => call<void>("DELETE", `/elements/${q(refKey)}`),
    onSuccess: () => {
      // Si torna all'elenco da cui l'elemento viene (il catalogo delle applicazioni per
      // un'applicazione), al posto della sua pagina: con «indietro» non riappare. La scheda in
      // memoria si toglie, così nessuna pagina la mostra più come se esistesse.
      const type = qc.getQueryData<ElementDetail>(["element", refKey])?.element.type;
      qc.removeQueries({ queryKey: ["element", refKey] });
      qc.removeQueries({ queryKey: ["element-deletion", refKey] });
      void navigate({ ...elencoDi(type), replace: true });
      void qc.invalidateQueries();
    },
  });
  const c = check.data;
  if (!c?.allowed) return null;
  return (
    <section className="flex flex-col gap-2" data-testid="elimina-elemento">
      <span className="label border-b-2 border-rule pb-1.5">{tr("usabilita.b4.del.titolo")}</span>
      {c.can_delete ? (
        confirm ? (
          <div className="flex flex-col gap-2 text-[12.5px]">
            <span>{c.relations > 0 ? tr("usabilita.b4.del.confermaLegami", { count: c.relations }) : tr("usabilita.b4.del.conferma")}</span>
            <div className="flex flex-wrap gap-2">
              <button className="btn btn-danger py-1" disabled={del.isPending} onClick={() => del.mutate()}>{tr("usabilita.b4.del.elimina")}</button>
              <button className="btn py-1" onClick={() => setConfirm(false)}>{tr("governance.compliance.annulla")}</button>
            </div>
          </div>
        ) : (
          <>
            <span className="text-[12px] text-muted">{tr("usabilita.b4.del.aiuto")}</span>
            <div>
              <button className="btn py-1" onClick={() => setConfirm(true)}>{tr("usabilita.b4.del.elimina")}</button>
            </div>
          </>
        )
      ) : (
        <span className="text-[12px] text-muted">
          {tr("usabilita.b4.del.storia", { what: c.blockers.map((b) => tr(`usabilita.b4.del.b.${b.code}` as Key, { count: b.count })).join(", ") })}
        </span>
      )}
      <ErrorNote error={del.error} />
    </section>
  );
}
