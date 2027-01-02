// Il disaccordo sull'esito di una valutazione (internal/modules/reviews/disagreement.go): chi l'ha chiesta dice che
// non è d'accordo, con il perché; la valutazione sale al livello sopra, che conferma l'esito o lo cambia.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import type { ReviewView } from "../../api";
import { reviewsApi } from "../../api/reviewsApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { Markdown } from "../../components/markdown";

const when = (at?: string | null) => (at ? fmtDateTime(at, { dateStyle: "medium", timeStyle: "short" }) : "");

export function ReviewDispute({
  v,
  reviewKey,
  onDone,
}: {
  v: ReviewView;
  reviewKey: string;
  onDone: (nv?: ReviewView) => void;
}) {
  const t = useT();
  const d = v.dispute;
  // Chiusa dalle risposte: il disaccordo non sale di un livello, va al team che non l'aveva ancora vista.
  const byAnswers = !!v.answers_close?.closed;
  const [asking, setAsking] = useState(false);
  const [note, setNote] = useState("");
  const [outcome, setOutcome] = useState(v.review.outcome ?? "");
  const open = useMutation({
    mutationFn: () => reviewsApi.openDispute(reviewKey, note.trim()),
    onSuccess: (nv) => (setNote(""), setAsking(false), onDone(nv)),
  });
  const decide = useMutation({
    mutationFn: () => reviewsApi.decideDispute(reviewKey, outcome, note.trim()),
    onSuccess: (nv) => (setNote(""), onDone(nv)),
  });

  if (!d) {
    if (!v.can.dispute) return null;
    return (
      <section id="disaccordo" className="flex scroll-mt-32 flex-col gap-2" data-testid="disaccordo">
        {!asking ? (
          <button
            type="button"
            className="btn touch-44 self-start"
            onClick={() => setAsking(true)}
            data-testid="disaccordo-apri"
          >
            {t("work.disaccordo.open")}
          </button>
        ) : (
          <form
            className="flex flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              open.mutate();
            }}
          >
            <SectionTitle>{t("work.disaccordo.titolo")}</SectionTitle>
            <p className="m-0 text-[12.5px] text-muted">
              {byAnswers
                ? t("work.reviews.answersClose.disputeHelp", { team: v.review.team })
                : t("work.disaccordo.openHelp")}
            </p>
            <label className="flex flex-col gap-1 text-[13px]">
              {t("work.disaccordo.why")}
              <textarea
                className="field min-h-[80px]"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                required
                aria-required
                data-testid="disaccordo-nota"
              />
            </label>
            <span className="flex flex-wrap gap-2">
              <button
                className="btn btn-primary touch-44"
                disabled={!note.trim() || open.isPending}
                data-testid="disaccordo-invia"
              >
                {t(byAnswers ? "work.reviews.answersClose.disputeSend" : "work.disaccordo.send")}
              </button>
              <button type="button" className="btn touch-44" onClick={() => setAsking(false)}>
                {t("work.disaccordo.annulla")}
              </button>
            </span>
            <ErrorNote error={open.error} />
          </form>
        )}
      </section>
    );
  }

  const sel = v.outcomes.find((o) => o.key === outcome);
  const accepted = v.prescriptions.filter((p) => p.status === "accepted").length;
  const hint =
    sel?.polarity === "conditional" && accepted === 0
      ? t("work.reviews.hintConditional")
      : sel?.polarity === "positive" && accepted > 0
        ? t("work.reviews.hintPositive")
        : "";
  return (
    <section id="disaccordo" className="flex scroll-mt-32 flex-col gap-2" data-testid="disaccordo">
      <SectionTitle>{t("work.disaccordo.titolo")}</SectionTitle>
      <div className={d.open ? "flex flex-col gap-1 border-l-[3px] border-flag pl-3" : "flex flex-col gap-1"}>
        <p className="m-0 text-[13px]" data-testid="disaccordo-stato">
          {d.open
            ? t("work.disaccordo.aperto", { who: d.who ?? "" })
            : t(d.decision === "changed" ? "work.disaccordo.cambiato" : "work.disaccordo.confirmed", {
                before: d.previous_label ?? "",
                after: v.review.outcome_label ?? "",
              })}
        </p>
        <p className="m-0 text-[12.5px] text-muted">
          {t("work.disaccordo.di", { who: d.by ?? "—", when: when(d.at) })}
        </p>
        <div className="break-words text-[13px]">
          <Markdown text={d.note} />
        </div>
        {!d.open && d.decision === "changed" && (
          // L'esito nuovo, con la motivazione di chi ha deciso, sta nel riquadro dell'esito: qui resta quello di prima.
          <>
            <p className="m-0 text-[12.5px] text-muted" data-testid="disaccordo-prima">
              {byAnswers
                ? t("work.reviews.answersClose.previous", { before: d.previous_label ?? "" })
                : t("work.disaccordo.prima", { before: d.previous_label ?? "", who: v.review.decided_by ?? "—" })}
            </p>
            {v.review.decision_note && (
              <div className="break-words text-[13px]">
                <Markdown text={v.review.decision_note} />
              </div>
            )}
          </>
        )}
        {!d.open && d.decision !== "changed" && (
          <>
            <p className="m-0 text-[12.5px] text-muted">
              {t("work.disaccordo.decidedBy", { who: d.decided_by ?? "—", when: when(d.decided_at) })}
            </p>
            {d.decision_note && (
              <div className="break-words text-[13px]">
                <Markdown text={d.decision_note} />
              </div>
            )}
          </>
        )}
      </div>
      {d.open && v.can.decide_dispute && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            decide.mutate();
          }}
          data-testid="disaccordo-decisione"
        >
          {d.by_admin && (
            <p className="m-0 border-l-[3px] border-flag pl-3 text-[13px]" data-testid="disaccordo-ufficio">
              {t("work.disaccordo.ufficio", { who: d.who ?? "" })}
            </p>
          )}
          <p className="m-0 text-[12.5px] text-muted">{t("work.disaccordo.decideHelp")}</p>
          <div role="radiogroup" aria-label={t("work.disaccordo.esito")} className="flex flex-col gap-1.5">
            {v.outcomes.map((o) => (
              <label key={o.key} className="touch-44 flex items-center gap-2 text-[13px] md:min-h-0">
                <input
                  type="radio"
                  name="disaccordo-esito"
                  checked={outcome === o.key}
                  onChange={() => setOutcome(o.key)}
                  data-testid={`disaccordo-esito-${o.key}`}
                />
                <span>
                  {o.label}
                  {o.key === v.review.outcome ? ` · ${t("work.disaccordo.current")}` : ""}
                </span>
              </label>
            ))}
          </div>
          {hint && <p className="m-0 text-[12.5px] text-flag">{hint}</p>}
          <label className="flex flex-col gap-1 text-[13px]">
            {t("work.disaccordo.motivo")}
            <textarea
              className="field min-h-[80px]"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              required
              aria-required
              data-testid="disaccordo-motivo"
            />
          </label>
          <button
            className="btn btn-primary touch-44 self-start"
            disabled={!outcome || !!hint || !note.trim() || decide.isPending}
            data-testid="disaccordo-decidi"
          >
            {outcome === v.review.outcome ? t("work.disaccordo.conferma") : t("work.disaccordo.cambia")}
          </button>
          <ErrorNote error={decide.error} />
        </form>
      )}
    </section>
  );
}
