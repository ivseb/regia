// «Dove serve» del controllo con «Non si applica qui».
//
// Ogni perimetro in cui il controllo serve (un'applicazione, un processo, un'entità legale o
// tutta l'organizzazione) si può dichiarare «non applicabile», con la motivazione. La rotta è
// PUT /grc/controls/{ref}/scopes: l'elenco intero delle decisioni a mano sostituisce quello di
// prima, quindi qui si rimandano anche le altre. Se le modifiche sensibili chiedono il sì di un
// secondo responsabile (quattro occhi, voce «control_applicability»), la decisione resta in
// attesa e la riga di ProposteInAttesa lo dice. Con una proposta già in attesa la nuova parte dal
// suo contenuto (anche il server la ricostruisce così): due esclusioni di fila restano tutte e due,
// e la riga del perimetro dice «in attesa di approvazione».
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { grcApi, type ControlView, type DecisionView, type Scope, type ScopeDecision } from "../../api/grcApi";
import { isProposed } from "../../lib/fourEyesModel";
import { fourEyesApi } from "../../api/fourEyesApi";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { tr } from "../../i18n/core";
import { scopeLabel } from "./grc-ui";
import { WaitingProposals } from "../../components/WaitingProposals";

const scopeId = (s: Scope) => `${s.kind}:${s.id ?? ""}`;

/** Le decisioni a mano (senza regola) come le vuole la rotta. */
function manual(c: ControlView): ScopeDecision[] {
  return c.scopes
    .filter((d) => !d.rule)
    .map((d) => ({
      scope: d.scope.kind,
      target: d.scope.id,
      status: d.status as ScopeDecision["status"],
      justification: d.justification || undefined,
    }));
}

/** Le decisioni della proposta in attesa sul controllo (null se non ce n'è una). */
async function pendingDecisions(refKey: string): Promise<ScopeDecision[] | null> {
  const list = await fourEyesApi.list({ kind: "control_applicability", key: refKey });
  const p = list.items.find((x) => x.status === "pending");
  if (!p) return null;
  const d = await fourEyesApi.get(p.id);
  const items = (d.after as { items?: ScopeDecision[] } | undefined)?.items;
  return Array.isArray(items) ? items : null;
}

export function ControlScopes({ c, refKey }: { c: ControlView; refKey: string }) {
  const qc = useQueryClient();
  const pending = useQuery({
    queryKey: ["config-proposals", "control_applicability", refKey],
    queryFn: () => pendingDecisions(refKey),
    enabled: c.can.edit,
  });
  const [open, setOpen] = useState<string | null>(null);
  const [reason, setReason] = useState("");
  const [proposed, setProposed] = useState(false);
  const save = useMutation({
    mutationFn: (items: ScopeDecision[]) => grcApi.setControlScopes(refKey, items),
    onSuccess: (r) => {
      setProposed(isProposed(r));
      setOpen(null);
      setReason("");
      qc.invalidateQueries({ queryKey: ["grc"] });
      qc.invalidateQueries({ queryKey: ["config-proposals"] });
      qc.invalidateQueries({ queryKey: ["element", refKey] });
      qc.invalidateQueries({ queryKey: ["activity"] });
    },
  });
  if (!c.operational)
    return (
      <p className="m-0 text-[13px] text-muted">
        {tr("governance.compliancesections.control_covers_requirements", { phase: c.phase })}
      </p>
    );
  const excluded = c.scopes.filter((d) => d.status === "not_applicable");
  // La base è la proposta in attesa, se c'è; altrimenti le decisioni in vigore.
  const base = pending.data ?? manual(c);
  const waiting = new Set(
    (pending.data ?? []).filter((d) => d.status === "not_applicable").map((d) => `${d.scope}:${d.target ?? ""}`),
  );
  const exclude = (s: Scope) => {
    const others = base.filter((d) => `${d.scope}:${d.target ?? ""}` !== scopeId(s));
    save.mutate([...others, { scope: s.kind, target: s.id, status: "not_applicable", justification: reason.trim() }]);
  };
  const include = (d: DecisionView) =>
    save.mutate(base.filter((x) => `${x.scope}:${x.target ?? ""}` !== scopeId(d.scope)));
  return (
    <section className="flex flex-col gap-2" aria-label={tr("governance.compliancesections.dove_serve")}>
      <SectionTitle>{tr("governance.compliancesections.dove_serve")}</SectionTitle>
      <WaitingProposals kinds={["control_applicability"]} objKey={refKey} />
      {proposed && (
        <p role="status" className="m-0 text-[12.5px] text-muted" data-testid="perimetro-in-attesa">
          {tr("governance.controlScopes.pending")}
        </p>
      )}
      {c.needs.length === 0 && (
        <p className="m-0 text-muted">{tr("governance.compliancesections.linked_requirements_cannot")}</p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {c.needs.map((n) => {
          const id = scopeId(n.scope);
          return (
            <li key={id} className="flex flex-col gap-1 border-b border-hair py-1.5" data-testid="perimetro">
              <span className="flex flex-wrap items-baseline gap-x-2">
                <span className="font-medium">{scopeLabel(n.scope)}</span>
                <span
                  className={`text-[12.5px] ${n.status === "ok" ? "text-ok" : n.status === "expiring" ? "text-flag" : "text-danger"}`}
                >
                  {n.status === "ok"
                    ? tr("governance.compliancesections.valid_evidence")
                    : n.status === "expiring"
                      ? tr("governance.compliancesections.evidence_expiring")
                      : tr("governance.compliancesections.missing_valid_evidence")}
                </span>
                {waiting.has(id) && (
                  <span className="text-[12.5px] text-flag" data-testid="perimetro-in-approvazione">
                    {tr("governance.controlScopes.pendingRow")}
                  </span>
                )}
                {c.can.edit && open !== id && !waiting.has(id) && (
                  <button
                    className="ml-auto text-[12.5px] text-accent"
                    onClick={() => {
                      setOpen(id);
                      setReason("");
                    }}
                  >
                    {tr("governance.controlScopes.doesNotApply")}
                  </button>
                )}
              </span>
              <span className="font-mono text-[11.5px] text-muted">{n.requirements.join(", ")}</span>
              {open === id && (
                <form
                  className="flex flex-col gap-2 border-l-2 border-accent pl-3"
                  onSubmit={(e: FormEvent) => {
                    e.preventDefault();
                    exclude(n.scope);
                  }}
                >
                  <label className="flex flex-col gap-1">
                    <span className="label">
                      {tr("governance.controlScopes.motivazione", { scope: scopeLabel(n.scope) })}
                    </span>
                    <textarea
                      className="field min-h-16"
                      required
                      maxLength={2000}
                      autoFocus
                      value={reason}
                      onChange={(e) => setReason(e.target.value)}
                    />
                  </label>
                  <div className="flex flex-wrap gap-2">
                    <button className="btn btn-primary" disabled={save.isPending || !reason.trim()}>
                      {tr("governance.controlScopes.conferma")}
                    </button>
                    <button type="button" className="btn" onClick={() => setOpen(null)}>
                      {tr("governance.compliance.annulla")}
                    </button>
                  </div>
                </form>
              )}
            </li>
          );
        })}
      </ul>
      {excluded.length > 0 && (
        <>
          <span className="label mt-2 text-muted">{tr("governance.controlScopes.excluded")}</span>
          <ul className="m-0 flex list-none flex-col p-0" data-testid="perimetri-esclusi">
            {excluded.map((d) => (
              <li key={scopeId(d.scope)} className="flex flex-col gap-0.5 border-b border-hair py-1.5">
                <span className="flex flex-wrap items-baseline gap-x-2">
                  <span className="font-medium">{scopeLabel(d.scope)}</span>
                  <span className="text-[12.5px] text-muted">
                    {d.rule
                      ? tr("governance.controlScopes.fromRule", { rule: d.rule })
                      : tr("governance.controlScopes.notApplicable")}
                  </span>
                  {c.can.edit && !d.rule && (
                    <button
                      className="ml-auto text-[12.5px] text-accent"
                      disabled={save.isPending}
                      onClick={() => include(d)}
                    >
                      {tr("governance.controlScopes.reapply")}
                    </button>
                  )}
                </span>
                {d.justification && <span className="text-[12.5px]">«{d.justification}»</span>}
                {d.decided_by && (
                  <span className="text-[11.5px] text-muted">
                    {tr("governance.controlScopes.decidedBy", { who: d.decided_by, date: date(d.decided_at) })}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}
