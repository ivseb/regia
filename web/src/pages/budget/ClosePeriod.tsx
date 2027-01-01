// Chiusura guidata di un periodo: area per area che cosa torna all'area sopra, passa al periodo dopo o si perde; avviso su ordini
// e spese che la chiusura non tocca; conferma; annullamento.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { budgetApi, type BudgetPeriod } from "../../api";
import { useT } from "../../i18n/react";
import { ErrorNote, Loading } from "../../components/ui";
import { ClosingLines } from "./ClosingLines";
import { OpenDecisions } from "./OpenDecisions";
import { mny } from "./budget-ui";

export function ClosePeriod({ period, cur, onClose }: { period: BudgetPeriod; cur: string; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [approve, setApprove] = useState(false);
  const [result, setResult] = useState<{ ret: number; carry: number; lapse: number } | null>(null);
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["budget"] });
    qc.invalidateQueries({ queryKey: ["finance"] });
    qc.invalidateQueries({ queryKey: ["ranking"] });
  };
  const preview = useQuery({
    queryKey: ["budget", "close-preview", period.id, period.status],
    queryFn: () => budgetApi.closePreview(period.id),
    enabled: period.status !== "closed",
  });
  const start = useMutation({ mutationFn: () => budgetApi.startClosing(period.id), onSuccess: refresh });
  const close = useMutation({
    mutationFn: () => budgetApi.closePeriod(period.id, approve),
    onSuccess: (c) => {
      setResult({ ret: c.return_cents, carry: c.carry_cents, lapse: c.lapse_cents });
      refresh();
    },
  });
  const p = preview.data;
  return (
    <section
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      aria-label={t("budget.close.heading", { name: period.name })}
    >
      <div className="flex items-baseline gap-3">
        <h2 className="m-0 text-[17px] font-bold">{t("budget.close.heading", { name: period.name })}</h2>
        <button className="ml-auto text-[12px] text-muted underline hover:text-fg" onClick={onClose}>
          {t("common.close")}
        </button>
      </div>
      <p className="m-0 max-w-[75ch] text-[13px] text-muted">{t("budget.close.intro")}</p>
      {preview.isPending && period.status !== "closed" && <Loading rows={2} />}
      <ErrorNote error={preview.error ?? start.error ?? close.error} />
      {result && (
        <p role="status" className="m-0 font-semibold text-ok">
          {t("budget.close.done", {
            ret: mny(result.ret, cur),
            carry: mny(result.carry, cur),
            lapse: mny(result.lapse, cur),
          })}
        </p>
      )}
      {p && !result && (
        <>
          <dl className="m-0 flex flex-wrap gap-x-8 gap-y-2">
            {[
              [t("budget.close.totalReturn"), p.return_cents],
              [t("budget.close.carry"), p.carry_cents],
              [t("budget.close.lapse"), p.lapse_cents],
            ]
              .filter(([, v]) => v)
              .map(([k, v]) => (
                <div key={k as string} className="flex flex-col">
                  <dt className="label text-muted">{k}</dt>
                  <dd className="m-0 font-mono text-[17px] font-semibold tabular">{mny(v as number, cur)}</dd>
                </div>
              ))}
          </dl>
          {p.open_commitments > 0 && (
            <p className="m-0 font-semibold text-flag">
              {t("budget.close.openCommitments", { count: p.open_commitments })}
            </p>
          )}
          {p.next_period_missing && <p className="m-0 font-semibold text-danger">{t("budget.close.noNextPeriod")}</p>}
          {p.next_period && p.carry_cents > 0 && (
            <p className="m-0 text-[12.5px] text-muted">{t("budget.close.next", { name: p.next_period })}</p>
          )}
          <OpenDecisions items={p.open_decisions} cur={cur} />
          <ClosingLines lines={p.lines} cur={cur} />
          {period.status === "open" && (
            <div className="flex flex-col gap-2">
              <p className="m-0 text-[12.5px] text-muted">{t("budget.close.startHelp")}</p>
              <div>
                <button className="btn btn-primary" disabled={start.isPending} onClick={() => start.mutate()}>
                  {t("budget.close.start")}
                </button>
              </div>
            </div>
          )}
          {period.status === "closing" && (
            <div className="flex flex-col gap-2">
              {p.needs_approval && (
                <label className="flex items-start gap-2 text-[13px]">
                  <input
                    type="checkbox"
                    className="mt-1"
                    checked={approve}
                    onChange={(e) => setApprove(e.target.checked)}
                  />
                  {t("budget.close.approveCarry", { amount: mny(p.carry_cents, cur) })}
                </label>
              )}
              <div className="flex gap-2">
                <button
                  className="btn btn-primary"
                  disabled={close.isPending || !p.can_confirm || (p.needs_approval && !approve)}
                  onClick={() => close.mutate()}
                >
                  {t("budget.close.confirm")}
                </button>
                <button className="btn" onClick={onClose}>
                  {t("common.cancel")}
                </button>
              </div>
            </div>
          )}
        </>
      )}
    </section>
  );
}

/** Annulla l'ultima chiusura di un periodo chiuso; se non si può più, dice perché. */
export function UndoClose({ period }: { period: BudgetPeriod }) {
  const t = useT();
  const qc = useQueryClient();
  const closures = useQuery({
    queryKey: ["budget", "closures", period.id],
    queryFn: () => budgetApi.closures(period.id),
  });
  const blocked = closures.data?.items.find((c) => c.status === "confirmed")?.undo_blocked;
  const undo = useMutation({
    mutationFn: () => budgetApi.undoClose(period.id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["budget"] });
      qc.invalidateQueries({ queryKey: ["finance"] });
    },
  });
  return (
    <span className="flex flex-col gap-1">
      <button className="btn" disabled={undo.isPending || !closures.data || !!blocked} onClick={() => undo.mutate()}>
        {t("budget.close.undo")}
      </button>
      {blocked && <span className="text-[12.5px] text-muted">{t(`errors.${blocked}`)}</span>}
      <ErrorNote error={closures.error ?? undo.error} />
    </span>
  );
}
