// La valutazione che nessuno decide (internal/modules/reviews/answers_close.go): prima dell'invio dice che si chiude da
// sola e con quale esito; se invece tocca al team, dice perché.
import type { ReviewView, TransitionView } from "../../api";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";

/** Sotto i passaggi: che cosa succede inviandola, oppure perché non si è chiusa da sola. */
export function AnswersCloseNote({ v }: { v: ReviewView }) {
  const t = useT();
  const c = v.answers_close;
  if (!c || c.closed || v.review.outcome) return null;
  const why = c.why && t(`work.reviews.answersClose.why.${c.why}`);
  const team = v.review.team;
  const directives = v.prescriptions.filter((p) => p.status === "proposed").length;
  const text = () => {
    if (c.outcome) return t("work.reviews.answersClose.willClose", { outcome: c.outcome.label });
    if (!c.send_to) return t("work.reviews.answersClose.went", { why: why ?? "" });
    if (c.why === "missing") return t("work.reviews.answersClose.notYet", { team });
    return t("work.reviews.answersClose.willGo", { team, why: why ?? "" });
  };
  return (
    <p
      role="status"
      className="m-0 max-w-[760px] border-l-2 border-accent pl-3 text-[13px]"
      data-testid="chiusura-risposte"
    >
      {text()}
      {c.outcome && directives > 0 && ` ${t("work.reviews.answersClose.directives", { count: directives })}`}
    </p>
  );
}

/** Il testo di un passaggio: quello che invia la valutazione dice che la chiude, se l'esito c'è già. */
export function useTransitionLabel(v: ReviewView) {
  const t = useT();
  return (x: TransitionView) =>
    v.answers_close?.outcome && x.to === v.answers_close.send_to
      ? t("work.reviews.answersClose.send")
      : x.label || x.to;
}

/** Al posto della firma di chi ha deciso. */
export function ClosedByAnswers({ at }: { at: string | null }) {
  const t = useT();
  return (
    <p className="m-0 text-[12.5px] text-muted" data-testid="chiusa-dalle-risposte">
      {t("work.reviews.answersClose.closed", {
        when: at ? fmtDateTime(at, { dateStyle: "medium", timeStyle: "short" }) : "",
      })}
    </p>
  );
}
