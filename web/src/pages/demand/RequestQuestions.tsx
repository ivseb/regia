// Le domande aperte di una richiesta: ciascuna con chi risponde, e la risposta scritta sotto.
import { useEffect, useState } from "react";
import type { ElementDetail } from "../../api";
import { requestQuestionsApi, type NewQuestion, type RequestQuestion } from "../../api/requestQuestionsApi";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useRequestChange, useRequestSummary } from "./requestPage";
import { AnswerForm, AskForm } from "./QuestionForms";
import { QUESTIONS_ID, cameForQuestions, onQuestionsAsked, questionsTarget, startAnswering } from "./openQuestions";

const EMPTY: NewQuestion = { question: "", who: "", member_id: "" };

function Row({
  detail,
  x,
  edit,
  first = false,
  writing = false,
  stopWriting,
}: {
  detail: ElementDetail;
  x: RequestQuestion;
  edit: boolean;
  /** La domanda che si porta in vista a chi arriva per rispondere. */ first?: boolean;
  /** Chi è arrivato per rispondere trova la casella già aperta. */ writing?: boolean;
  stopWriting?: () => void;
}) {
  const t = useT();
  const [mode, setMode] = useState<"" | "answer" | "change">("");
  const drop = useRequestChange(detail, () => requestQuestionsApi.drop(x.id));
  const close = () => setMode("");
  const answered = !!x.answered_at;
  const answering = mode === "answer" || (mode === "" && writing);
  const mine = !!x.mine && !answered;
  // La domanda di un altro: chi modifica la richiesta può scriverne la risposta, ma non è un compito suo.
  const forOther = !mine && !answered && !!x.who;
  useEffect(() => (answering && mine ? startAnswering() : undefined), [answering, mine]);
  const quiet = "min-h-6 text-[12.5px] text-accent underline";
  return (
    <li
      className="flex flex-col gap-2 border-b border-hair py-2.5 last:border-b-0"
      data-testid="domanda"
      {...(first ? questionsTarget : {})}
    >
      {mode === "change" ? (
        <AskForm
          detail={detail}
          start={{ question: x.question, who: x.who ?? "", member_id: x.member_id ?? "" }}
          save={(v) => requestQuestionsApi.change(x.id, v)}
          close={close}
        />
      ) : (
        <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1.5">
          <span className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5">
            <span className="break-words">{x.question}</span>
            {answered ? (
              <span className="border-l-[3px] border-hair pl-2.5 break-words whitespace-pre-wrap">{x.answer}</span>
            ) : null}
            {!mine && (
              <span className="text-[12.5px] text-muted">
                {answered
                  ? t("requestPage.answered", { who: x.answered_by ?? "", date: date(x.answered_at) })
                  : x.who
                    ? t("summary.who", { who: x.who })
                    : t("requestPage.whoMissing")}
              </span>
            )}
          </span>
          {mode === "" && !answering && (
            <span className="flex flex-wrap items-center gap-3">
              {edit && !answered && (
                <button type="button" className={quiet} onClick={() => setMode("change")}>
                  {t(x.who ? "requestPage.changeWho" : "requestPage.setWho")}
                </button>
              )}
              {edit && (
                <button
                  type="button"
                  className={quiet}
                  aria-label={t("requestPage.drop", { question: x.question })}
                  disabled={drop.isPending}
                  onClick={() => drop.mutate(undefined)}
                >
                  {t("requestPage.remove")}
                </button>
              )}
              {x.can_answer && (
                <button
                  type="button"
                  className={answered || forOther ? quiet : "btn"}
                  onClick={() => setMode("answer")}
                >
                  {t(answered ? "whatIsAsked.edit" : forOther ? "requestPage.answerFor" : "requestPage.answer")}
                </button>
              )}
            </span>
          )}
        </div>
      )}
      {answering && (
        <AnswerForm
          detail={detail}
          x={x}
          close={close}
          cancel={() => {
            close();
            stopWriting?.();
          }}
        />
      )}
      <ErrorNote error={drop.error} />
    </li>
  );
}

/** Senza domande e senza poterne aggiungere la sezione non c'è. */
export function RequestQuestions({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const [adding, add] = useState(false);
  const q = useRequestSummary(detail).data?.questions;
  const loaded = !!q;
  const [came, setCame] = useState(false);
  useEffect(() => onQuestionsAsked(() => setCame(true)), []);
  // Le domande arrivano dopo la pagina: chi è venuto per rispondere si porta qui quando ci sono.
  useEffect(() => {
    if (!loaded || !cameForQuestions()) return;
    setCame(true);
    document.querySelector(`[data-rimedio="${questionsTarget["data-rimedio"]}"]`)?.scrollIntoView({ block: "center" });
  }, [loaded]);
  if (!q || (q.items.length === 0 && !q.can_edit)) return null;
  const open = q.items.filter((x) => !x.answered_at);
  const done = q.items.filter((x) => x.answered_at);
  const mine = open.filter((x) => x.mine);
  const others = open.filter((x) => !x.mine);
  const first = mine[0] ?? open[0];
  return (
    <section
      id={QUESTIONS_ID}
      className="flex max-w-3xl min-w-0 scroll-mt-24 flex-col gap-2"
      aria-label={t("requestPage.questions")}
      data-testid="domande-richiesta"
    >
      {q.items.length > 0 && (
        <SectionTitle>
          {t("requestPage.questions")}
          {open.length > 0 && <span className="pillola pillola-flag ml-2 tabular">{open.length}</span>}
        </SectionTitle>
      )}
      {mine.length > 0 && (
        <div className="flex flex-col border-l-[3px] border-accent bg-sel/60 px-3 py-2.5" data-testid="domande-mie">
          <h3 className="m-0 text-[15px] font-bold">{t("summary.mine")}</h3>
          <ul className="m-0 flex list-none flex-col p-0">
            {mine.map((x) => (
              <Row
                key={x.id}
                detail={detail}
                x={x}
                edit={q.can_edit}
                first={x === first}
                writing={came && x === first}
                stopWriting={() => setCame(false)}
              />
            ))}
          </ul>
        </div>
      )}
      {mine.length > 0 && others.length > 0 && (
        <h3 className="m-0 mt-2 text-[13px] font-semibold text-muted">
          {t("requestPage.waitOthers", { count: others.length })}
        </h3>
      )}
      {others.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0" data-testid="domande-altri">
          {others.map((x) => (
            <Row key={x.id} detail={detail} x={x} edit={q.can_edit} first={x === first} />
          ))}
        </ul>
      )}
      {done.length > 0 && (
        <details>
          <summary className="min-h-6 cursor-pointer text-[13px]">
            {t("requestPage.done", { count: done.length })}
          </summary>
          <ul className="m-0 flex list-none flex-col p-0">
            {done.map((x) => (
              <Row key={x.id} detail={detail} x={x} edit={q.can_edit} />
            ))}
          </ul>
        </details>
      )}
      {q.can_edit &&
        (adding ? (
          <AskForm
            detail={detail}
            start={EMPTY}
            save={(v) => requestQuestionsApi.ask(detail.element.id, v)}
            close={() => add(false)}
          />
        ) : (
          <button type="button" className="min-h-6 self-start text-accent underline" onClick={() => add(true)}>
            {t("requestPage.add")}
          </button>
        ))}
    </section>
  );
}
