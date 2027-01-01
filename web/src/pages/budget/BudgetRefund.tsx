// «Chiudi e restituisci il budget non impegnato»: l'anteprima («tornano 74 k€ a Direzione Sinistri») prima
// della conferma. Il progetto si annulla, la richiesta si chiude (se non ha altri progetti) e ciò che non è impegnato (né ordinato né
// consuntivato) torna al padre con un movimento «return» tracciato.
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, Loading } from "../../components/ui";
import { moneyExact, moneyShort } from "../../lib/money";
import { useT } from "../../i18n/react";
import { returnApi, returnKeys, type CloseMode } from "../../api/sendbackApi";

export function BudgetRefund({
  refKey,
  close: mode,
  held = false,
  onDone,
}: {
  refKey: string;
  /** Chi decide: se tocca al business, da qui parte solo la proposta. */
  close: CloseMode;
  /** Il progetto è già annullato: si chiude la richiesta, che ne tiene ancora i soldi. */
  held?: boolean;
  onDone: () => void;
}) {
  const proposes = mode.mode === "propose";
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: returnKeys.preview(refKey),
    queryFn: () => returnApi.closePreview(refKey),
    gcTime: 0,
  });
  const [reason, setReason] = useState("");
  const close = useMutation({
    mutationFn: async () => {
      if (proposes) await returnApi.create(refKey, { reason: reason.trim(), alternatives: [], close: true });
      else await returnApi.close(refKey, reason.trim());
    },
    onSuccess: () => {
      for (const k of [
        returnKeys.project(refKey),
        ["project-overview", refKey],
        ["project-plan", refKey],
        ["projects"],
        ["element"],
        ["budget"],
        ["todo"],
      ])
        void qc.invalidateQueries({ queryKey: k });
      onDone();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (reason.trim() && !close.isPending) close.mutate();
  };
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return <Loading className="m-0 text-muted" />;
  const b = q.data.budget;
  const keysOf = (stays: boolean) =>
    q.data.requests
      .filter((r) => r.open && r.stays_open === stays)
      .map((r) => r.key)
      .join(", ");
  const closing = keysOf(false);
  const staying = keysOf(true);
  const blocked = q.data.waiting && !q.data.by_admin;
  const title = t(held ? "sendback.held.action" : proposes ? "sendback.action.propose" : "sendback.close.title");
  const who = mode.deciders.join(", ");
  return (
    <form
      onSubmit={submit}
      className="flex max-w-[720px] flex-col gap-3 border border-hair p-3"
      data-testid="restituzione-form"
      aria-label={title}
    >
      <h4 className="m-0 text-[15px] font-bold">{title}</h4>
      <p className="m-0 text-[13px] text-muted">
        {proposes ? t("sendback.propose.intro", { who }) : t(held ? "sendback.held.intro" : "sendback.close.intro")}
      </p>
      {q.data.waiting && (
        <p className="m-0 border-l-2 border-flag pl-3 text-[13px]" role="note">
          {t(q.data.by_admin ? "sendback.close.waitingAdmin" : "sendback.close.waiting")}
        </p>
      )}
      <div data-testid="restituzione-anteprima" className="flex flex-col gap-1.5">
        {b.total_cents > 0 ? (
          <>
            <p className="m-0 font-semibold">{t("sendback.close.total", { amount: moneyShort(b.total_cents) })}</p>
            <ul className="m-0 flex list-none flex-col gap-0.5 p-0 text-[13.5px]">
              {b.by_target.map((x) => (
                <li key={x.parent_id}>
                  {t("sendback.close.target", {
                    amount: moneyShort(x.cents),
                    target: x.parent_label || t("budgetAreas.envelopeYear"),
                    period: x.fiscal_year || x.period,
                  })}
                </li>
              ))}
            </ul>
            <table className="mt-1 w-full border-collapse text-[12.5px]">
              <thead>
                <tr>
                  <th scope="col" className="label border-b border-rule py-1 text-left">
                    {t("sendback.close.col.node")}
                  </th>
                  <th scope="col" className="label border-b border-rule py-1 text-right">
                    {t("sendback.close.col.allocated")}
                  </th>
                  <th scope="col" className="label border-b border-rule py-1 text-right">
                    {t("sendback.close.col.used")}
                  </th>
                  <th scope="col" className="label border-b border-rule py-1 text-right">
                    {t("sendback.close.col.returns")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {b.lines.map((l) => (
                  <tr key={l.allocation_id} className="border-b border-hair">
                    <td className="py-1 pr-2">
                      {l.label} <span className="text-muted">· {l.period}</span>
                    </td>
                    <td className="py-1 text-right tabular">{moneyExact(l.allocated_cents)}</td>
                    <td className="py-1 text-right tabular">{moneyExact(l.used_cents)}</td>
                    <td className="py-1 text-right tabular font-semibold">{moneyExact(l.return_cents)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        ) : (
          <p className="m-0 text-[13.5px]">{t("sendback.close.nothing")}</p>
        )}
        {b.skipped_periods.map((p) => (
          <p key={p.name} className="m-0 text-[12.5px] text-flag">
            {t(`sendback.close.skipped.${p.status}`, { period: p.name })}
          </p>
        ))}
      </div>
      {closing && <p className="m-0 text-[13px] text-muted">{t("sendback.close.requests", { keys: closing })}</p>}
      {staying && <p className="m-0 text-[13px] text-muted">{t("sendback.close.requestsStay", { keys: staying })}</p>}
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("sendback.close.reason")}</span>
        <textarea
          className="field min-h-16"
          required
          maxLength={4000}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          data-testid="restituzione-motivo"
        />
      </label>
      <ErrorNote error={close.error} />
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary touch-44"
          disabled={!reason.trim() || close.isPending || blocked}
          data-testid="restituzione-conferma"
        >
          {t(proposes ? "sendback.propose.confirm" : held ? "sendback.held.confirm" : "sendback.close.confirm")}
        </button>
        <button type="button" className="btn btn-quiet touch-44" onClick={onDone}>
          {t("sendback.form.cancel")}
        </button>
      </div>
    </form>
  );
}
