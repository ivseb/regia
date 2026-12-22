// Portale: il progetto ha detto «così non si può» e la richiesta è tornata al business. Qui il business vede
// l'esito, la motivazione, i vincoli e le alternative e decide: prosegue con un'alternativa, chiede una
// variazione (più budget o più tempo) oppure chiude.
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, date } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { returnApi, returnKeys, type ReturnDecision, type ReturnRecord } from "../../api/sendbackApi";

const toCents = (s: string): number => {
  const clean = s.replace(/[^\d,.]/g, "").replace(",", ".");
  const n = Number(clean);
  return clean && Number.isFinite(n) ? Math.round(n * 100) : 0;
};

export function PortalSendbackDecision({ refKey, ended = false }: { refKey: string; ended?: boolean }) {
  const t = useT();
  const q = useQuery({ queryKey: returnKeys.request(refKey), queryFn: () => returnApi.request(refKey) });
  const v = q.data;
  if (!v?.return) return null;
  const r = v.return;
  if (r.status !== "open") return <Decided r={r} ended={ended} />;
  return (
    <section
      className="flex flex-col gap-3 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4"
      aria-label={t("sendback.portal.title")}
      data-testid="portale-ritorno"
    >
      <h2 className="m-0 text-[20px] font-bold">{t("sendback.portal.title")}</h2>
      <p className="m-0 text-[14px]">{t("sendback.portal.intro", { project: r.project_title })}</p>
      <dl className="m-0 flex flex-col gap-2 text-[14px]">
        <div>
          <dt className="label text-muted">{t("sendback.portal.outcome")}</dt>
          <dd className="m-0 font-semibold">{t("sendback.portal.notFeasible")}</dd>
        </div>
        {r.review && (
          <div>
            <dt className="label text-muted">{t("sendback.portal.review")}</dt>
            <dd className="m-0">
              {r.review.title}
              {r.review.outcome_label && <span className="text-muted"> — {r.review.outcome_label}</span>}
            </dd>
          </div>
        )}
        <div>
          <dt className="label text-muted">{t("sendback.reason")}</dt>
          <dd className="m-0 whitespace-pre-line">{r.reason}</dd>
        </div>
        {r.constraints && (
          <div>
            <dt className="label text-muted">{t("sendback.portal.constraints")}</dt>
            <dd className="m-0 whitespace-pre-line">{r.constraints}</dd>
          </div>
        )}
      </dl>
      {v.can_decide ? (
        <DecideForm refKey={refKey} r={r} byAdmin={v.by_admin} />
      ) : (
        <p className="m-0 text-[13.5px] text-muted">{t("sendback.portal.readOnly")}</p>
      )}
    </section>
  );
}

function Decided({ r, ended }: { r: ReturnRecord; ended: boolean }) {
  const t = useT();
  return (
    <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]" data-testid="portale-ritorno-deciso">
      {t(`sendback.portal.decided.${r.status}` as Key, {
        who: r.decided_by ?? "",
        day: r.decided_at ? date(r.decided_at) : "",
      })}
      {/* A richiesta conclusa il motivo è già scritto sotto, in «A che punto è». */}
      {r.decision_note && !ended && <span className="text-muted"> — {r.decision_note}</span>}
    </p>
  );
}

function DecideForm({ refKey, r, byAdmin }: { refKey: string; r: ReturnRecord; byAdmin: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [choice, setChoice] = useState<ReturnDecision>("proceed");
  const [alt, setAlt] = useState<number | null>(r.alternatives.length === 1 ? 0 : null);
  const [note, setNote] = useState("");
  const [budget, setBudget] = useState("");
  const [days, setDays] = useState("");
  const decide = useMutation({
    mutationFn: () =>
      returnApi.decide(refKey, {
        decision: choice,
        alternative: choice === "proceed" && alt != null ? alt : undefined,
        note: note.trim(),
        extra_budget_cents: choice === "variation" ? toCents(budget) : undefined,
        extra_days: choice === "variation" && days ? Number(days) : undefined,
      }),
    onSuccess: () => {
      for (const k of [returnKeys.request(refKey), ["portal"], ["portal-request", refKey], ["notifications"]])
        void qc.invalidateQueries({ queryKey: k });
    },
  });
  const needsAlt = choice === "proceed" && r.alternatives.length > 0 && alt == null;
  const needsNote = (choice === "close" || byAdmin) && !note.trim();
  const needsVar = choice === "variation" && !toCents(budget) && !Number(days);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!needsAlt && !needsNote && !needsVar && !decide.isPending) decide.mutate();
  };
  const choices: ReturnDecision[] = ["proceed", "variation", "close"];
  return (
    <form onSubmit={submit} className="flex flex-col gap-3" data-testid="portale-ritorno-decidi">
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label p-0 text-muted">{t("sendback.portal.choose")}</legend>
        {choices.map((c) => (
          <label key={c} className="flex items-start gap-2 text-[14px]">
            <input
              type="radio"
              name="ritorno-scelta"
              className="mt-1"
              checked={choice === c}
              onChange={() => setChoice(c)}
              data-testid={`ritorno-scelta-${c}`}
            />
            <span className="flex flex-col">
              <span className="font-semibold">{t(`sendback.portal.choice.${c}` as Key)}</span>
              <span className="text-[13px] text-muted">{t(`sendback.portal.choiceHint.${c}` as Key)}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {choice === "proceed" && r.alternatives.length > 0 && (
        <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
          <legend className="label p-0 text-muted">{t("sendback.portal.alternatives")}</legend>
          {r.alternatives.map((a, i) => (
            <label key={i} className="flex items-start gap-2 text-[14px]">
              <input
                type="radio"
                name="ritorno-alternativa"
                className="mt-1"
                checked={alt === i}
                onChange={() => setAlt(i)}
              />
              <span>
                {a.text}
                {a.cost_cents != null && <span className="text-muted"> · {moneyExact(a.cost_cents)}</span>}
                {a.days != null && <span className="text-muted"> · {t("sendback.days", { count: a.days })}</span>}
              </span>
            </label>
          ))}
        </fieldset>
      )}
      {choice === "variation" && (
        <div className="flex flex-wrap gap-3">
          <label className="flex w-40 flex-col gap-1">
            <span className="label text-muted">{t("sendback.portal.extraBudget")}</span>
            <input
              className="field tabular"
              inputMode="decimal"
              value={budget}
              onChange={(e) => setBudget(e.target.value)}
              data-testid="ritorno-extra-budget"
            />
          </label>
          <label className="flex w-32 flex-col gap-1">
            <span className="label text-muted">{t("sendback.portal.extraDays")}</span>
            <input
              className="field tabular"
              inputMode="numeric"
              value={days}
              onChange={(e) => setDays(e.target.value.replace(/\D/g, ""))}
              data-testid="ritorno-extra-giorni"
            />
          </label>
        </div>
      )}
      <label className="flex flex-col gap-1">
        <span className="label text-muted">
          {t(choice === "close" || byAdmin ? "sendback.portal.noteRequired" : "sendback.portal.note")}
        </span>
        <textarea
          className="field min-h-16"
          maxLength={4000}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          data-testid="ritorno-nota"
        />
      </label>
      {byAdmin && <p className="m-0 text-[12.5px] text-muted">{t("sendback.portal.byAdmin")}</p>}
      <ErrorNote error={decide.error} />
      <button
        className="btn btn-primary touch-44 self-start"
        disabled={needsAlt || needsNote || needsVar || decide.isPending}
        data-testid="ritorno-decidi"
      >
        {t("sendback.portal.submit")}
      </button>
    </form>
  );
}
