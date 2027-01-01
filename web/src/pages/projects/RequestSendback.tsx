// «Riporta alla richiesta» nella scheda del progetto: quando così non si può fare, il PM riporta la richiesta
// al business con l'esito, la motivazione, i vincoli e le alternative. Qui si vede anche lo stato («in attesa
// della decisione del business»), la storia delle decisioni e la chiusura con restituzione del budget.
import { MoneyInput } from "../../components/MoneyInput";
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { moneyExact, parseAmount } from "../../lib/money";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import {
  returnApi,
  returnKeys,
  type ReturnAlternatives,
  type ReturnProject,
  type ReturnRecord,
} from "../../api/sendbackApi";
import { BudgetRefund } from "../budget/BudgetRefund";

type Row = { text: string; cost: string; days: string };

/**
 * part="attesa": solo l'avviso «in attesa della decisione del business», che è uno stato e sta in cima alla Panoramica.
 * part="resto": il resto (proposte, azioni, storia, restituzioni), in fondo alla Panoramica.
 */
export function RequestSendback({ refKey, part = "resto" }: { refKey: string; part?: "attesa" | "resto" }) {
  const t = useT();
  const q = useQuery({ queryKey: returnKeys.project(refKey), queryFn: () => returnApi.project(refKey) });
  const [form, setForm] = useState<{ reviewId: string } | null>(null);
  const [closing, setClosing] = useState(false);
  const d = q.data;
  if (q.error || !d) return null;
  const mayAct = d.project_open && (d.can_return || d.can_close);
  if (part === "attesa") return d.waiting ? <Waiting r={d.waiting} /> : null;
  const adminHint = !!d.waiting && d.can_close && d.project_open && !closing;
  const nothing = d.history.length === 0 && d.budget_returns.length === 0 && !mayAct && !adminHint && !form;
  if (nothing) return null;
  const hasOpenRequest = d.requests.some((r) => r.open);
  // «Riporta alla richiesta» che oggi non si può usare (manca la configurazione o una richiesta aperta): sta nel gruppo «Altre azioni» con la sua spiegazione.
  const returnBlocked = d.can_return && (!d.configured || !hasOpenRequest);
  return (
    <section className="flex flex-col gap-3" aria-label={t("sendback.title")} data-testid="ritorno-richiesta">
      <SectionTitle>{t("sendback.title")}</SectionTitle>
      {!d.waiting && d.project_open && d.can_return && !form && d.proposals.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-0 p-0" data-testid="ritorno-proposte">
          {d.proposals.map((p) => (
            <li
              key={p.review_id}
              className="flex flex-wrap items-center gap-x-4 gap-y-2 border-l-4 border-flag py-2 pl-3"
            >
              <span className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5">
                <span className="font-semibold">
                  <span className="font-mono text-[12.5px] text-muted">{p.key}</span> {p.title}
                </span>
                <span className="text-[13px] text-muted">
                  {t(p.work_package ? "sendback.proposal.wp" : "sendback.proposal.project", {
                    outcome: p.outcome_label || t("sendback.proposal.negative"),
                  })}
                </span>
              </span>
              <button
                type="button"
                className="btn touch-44"
                disabled={!d.configured || !hasOpenRequest}
                onClick={() => setForm({ reviewId: p.review_id })}
              >
                {t("sendback.action.fromReview")}
              </button>
            </li>
          ))}
        </ul>
      )}
      {mayAct && !d.waiting && !form && !closing && (
        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap gap-2">
            {d.can_return && !returnBlocked && (
              <button
                type="button"
                className="btn touch-44"
                onClick={() => setForm({ reviewId: "" })}
                data-testid="ritorno-apri"
              >
                {t("sendback.action.open")}
              </button>
            )}
            {d.can_close && (
              <button
                type="button"
                className="btn touch-44"
                onClick={() => setClosing(true)}
                data-testid="ritorno-chiudi"
              >
                {t("sendback.action.close")}
              </button>
            )}
          </div>
          {d.can_return && !returnBlocked && (
            <p className="m-0 text-[13px] text-muted">{t("sendback.action.hint", { phase: d.return_phase })}</p>
          )}
          {returnBlocked && (
            <details className="text-[13px]" data-testid="ritorno-altre-azioni">
              <summary className="cursor-pointer text-accent underline">{t("sendback.action.others")}</summary>
              <div className="flex flex-col gap-2 pt-2">
                <button type="button" className="btn touch-44 self-start" disabled>
                  {t("sendback.action.open")}
                </button>
                {!d.configured ? (
                  <p className="m-0 text-flag" data-testid="ritorno-non-configurato">
                    {t("sendback.notConfigured")}
                  </p>
                ) : (
                  <p className="m-0 text-muted">{t("sendback.noOpenRequest")}</p>
                )}
              </div>
            </details>
          )}
        </div>
      )}
      {adminHint && <p className="m-0 text-[13px] text-muted">{t("sendback.waiting.adminHint")}</p>}
      {form && <ReturnForm refKey={refKey} data={d} reviewId={form.reviewId} onDone={() => setForm(null)} />}
      {closing && <BudgetRefund refKey={refKey} onDone={() => setClosing(false)} />}
      {d.budget_returns.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13.5px]" data-testid="ritorno-restituzioni">
          {d.budget_returns.map((b) => (
            <li key={b.id} className="border-l-2 border-ok pl-3">
              {t("sendback.returned", { amount: moneyExact(b.total_cents), day: date(b.created_at) })}
              {b.reason && <span className="text-muted"> — {b.reason}</span>}
            </li>
          ))}
        </ul>
      )}
      {d.history.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="ritorno-storia">
          {d.history.map((r) => (
            <li key={r.id} className="flex flex-col gap-0.5 border-t border-hair pt-2 text-[13.5px]">
              <span className="font-semibold">
                {t(`sendback.status.${r.status}` as Key, { request: r.request_key })}
              </span>
              <span className="text-muted">{t("sendback.history.reason", { reason: r.reason })}</span>
              {r.status === "proceed" && r.chosen_alternative != null && r.alternatives[r.chosen_alternative] && (
                <Chosen a={r.alternatives[r.chosen_alternative]} />
              )}
              {r.decision_note && (
                <span className="text-muted">
                  {t("sendback.history.note", { who: r.decided_by ?? "", note: r.decision_note })}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** La strada scelta dal business: è ciò che il progetto deve fare da qui in avanti, quindi non sta nel grigio. */
function Chosen({ a }: { a: ReturnAlternatives }) {
  const t = useT();
  return (
    <span data-testid="ritorno-scelta">
      {t("sendback.history.chosen", { text: a.text })}
      {a.cost_cents != null && <span className="text-muted"> · {moneyExact(a.cost_cents)}</span>}
      {a.days != null && <span className="text-muted"> · {t("sendback.days", { count: a.days })}</span>}
    </span>
  );
}

function Waiting({ r }: { r: ReturnRecord }) {
  const t = useT();
  return (
    <div
      className="flex flex-col gap-1.5 border-l-4 border-flag bg-sel/40 py-2.5 pr-3 pl-4"
      role="status"
      data-testid="ritorno-attesa"
    >
      <p className="m-0 font-semibold">{t("sendback.waiting.title")}</p>
      <p className="m-0 text-[13.5px]">
        {t("sendback.waiting.text", { request: r.request_key, day: date(r.created_at), who: r.created_by })}
      </p>
      <p className="m-0 text-[13.5px]">
        <span className="text-muted">{t("sendback.reason")}:</span> {r.reason}
      </p>
      {r.alternatives.length > 0 && (
        <ol className="m-0 pl-5 text-[13.5px]">
          {r.alternatives.map((a, i) => (
            <li key={i}>
              {a.text}
              {a.cost_cents != null && <span className="text-muted"> · {moneyExact(a.cost_cents)}</span>}
              {a.days != null && <span className="text-muted"> · {t("sendback.days", { count: a.days })}</span>}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function ReturnForm({
  refKey,
  data,
  reviewId,
  onDone,
}: {
  refKey: string;
  data: ReturnProject;
  reviewId: string;
  onDone: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const open = data.requests.filter((r) => r.open);
  const prop = data.proposals.find((p) => p.review_id === reviewId);
  const [request, setRequest] = useState(open[0]?.id ?? "");
  const [review, setReview] = useState(reviewId);
  const [reason, setReason] = useState(prop?.note ?? "");
  const [constraints, setConstraints] = useState("");
  const [rows, setRows] = useState<Row[]>([{ text: "", cost: "", days: "" }]);
  const set = (i: number, p: Partial<Row>) => setRows((rs) => rs.map((x, j) => (j === i ? { ...x, ...p } : x)));
  const create = useMutation({
    mutationFn: () =>
      returnApi.create(refKey, {
        request_id: request || undefined,
        review_id: review || undefined,
        reason: reason.trim(),
        constraints: constraints.trim(),
        alternatives: rows
          .filter((r) => r.text.trim())
          .map((r) => ({
            text: r.text.trim(),
            cost_cents: parseAmount(r.cost),
            days: r.days.trim() ? Number(r.days) : null,
          })),
      }),
    onSuccess: () => {
      for (const k of [
        returnKeys.project(refKey),
        ["project-overview", refKey],
        ["project-plan", refKey],
        ["element"],
        ["notifications"],
      ])
        void qc.invalidateQueries({ queryKey: k });
      onDone();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (reason.trim() && !create.isPending) create.mutate();
  };
  return (
    <form
      onSubmit={submit}
      className="flex max-w-[720px] flex-col gap-3 border border-hair p-3"
      data-testid="ritorno-form"
      aria-label={t("sendback.form.title")}
    >
      <h4 className="m-0 text-[15px] font-bold">{t("sendback.form.title")}</h4>
      <p className="m-0 text-[13px] text-muted">{t("sendback.form.intro", { phase: data.return_phase })}</p>
      {open.length > 1 && (
        <label className="flex flex-col gap-1">
          <span className="label text-muted">{t("sendback.form.request")}</span>
          <Select className="field" value={request} onChange={(e) => setRequest(e.target.value)}>
            {open.map((r) => (
              <option key={r.id} value={r.id}>
                {r.key} {r.title}
              </option>
            ))}
          </Select>
        </label>
      )}
      {data.proposals.length > 0 && (
        <label className="flex flex-col gap-1">
          <span className="label text-muted">{t("sendback.form.review")}</span>
          <Select className="field" value={review} onChange={(e) => setReview(e.target.value)}>
            <option value="">{t("sendback.form.noReview")}</option>
            {data.proposals.map((p) => (
              <option key={p.review_id} value={p.review_id}>
                {p.key} {p.title}
              </option>
            ))}
          </Select>
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("sendback.form.reason")}</span>
        <textarea
          className="field min-h-20"
          required
          maxLength={4000}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          data-testid="ritorno-motivo"
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("sendback.form.constraints")}</span>
        <textarea
          className="field min-h-14"
          maxLength={4000}
          value={constraints}
          onChange={(e) => setConstraints(e.target.value)}
        />
      </label>
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label p-0 text-muted">{t("sendback.form.alternatives")}</legend>
        <p className="m-0 text-[12.5px] text-muted">{t("sendback.form.alternativesHint")}</p>
        {rows.map((r, i) => (
          <div key={i} className="flex flex-wrap items-end gap-2" data-testid="ritorno-alternativa">
            <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
              <span className="sr-only">{t("sendback.form.altText", { n: i + 1 })}</span>
              <input
                className="field"
                maxLength={500}
                placeholder={t("sendback.form.altPlaceholder")}
                value={r.text}
                onChange={(e) => set(i, { text: e.target.value })}
              />
            </label>
            <label className="flex w-28 flex-col gap-1">
              <span className="label text-muted">{t("sendback.form.cost")}</span>
              <MoneyInput value={r.cost} onValue={(text) => set(i, { cost: text })} />
            </label>
            <label className="flex w-20 flex-col gap-1">
              <span className="label text-muted">{t("sendback.form.time")}</span>
              <input
                className="field tabular"
                inputMode="numeric"
                value={r.days}
                onChange={(e) => set(i, { days: e.target.value.replace(/\D/g, "") })}
              />
            </label>
            {rows.length > 1 && (
              <button
                type="button"
                className="btn btn-quiet touch-44"
                onClick={() => setRows(rows.filter((_, j) => j !== i))}
              >
                {t("sendback.form.removeAlt", { n: i + 1 })}
              </button>
            )}
          </div>
        ))}
        {rows.length < 10 && (
          <button
            type="button"
            className="btn btn-quiet touch-44 self-start"
            onClick={() => setRows([...rows, { text: "", cost: "", days: "" }])}
          >
            {t("sendback.form.addAlt")}
          </button>
        )}
      </fieldset>
      <ErrorNote error={create.error} />
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary touch-44"
          disabled={!reason.trim() || create.isPending}
          data-testid="ritorno-invia"
        >
          {t("sendback.form.submit")}
        </button>
        <button type="button" className="btn btn-quiet touch-44" onClick={onDone}>
          {t("sendback.form.cancel")}
        </button>
      </div>
    </form>
  );
}
