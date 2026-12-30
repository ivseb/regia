// Le domande aperte di una richiesta: ciascuna con chi risponde, e la risposta scritta sotto.
import { useEffect, useState, type FormEvent } from "react";
import type { ElementDetail } from "../../api";
import { requestQuestionsApi, type NewQuestion, type RequestQuestion } from "../../api/requestQuestionsApi";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";
import { useRequestChange, useRequestSummary } from "./requestPage";
import { QUESTIONS_ID, cameForQuestions, questionsTarget } from "./openQuestions";

const EMPTY: NewQuestion = { question: "", who: "", member_id: "" };

/** La domanda e a chi si chiede: una persona dell'organizzazione, che riceve l'avviso, o un nome a parole. */
function AskForm({
  detail,
  start,
  save,
  close,
}: {
  detail: ElementDetail;
  start: NewQuestion;
  save: (v: NewQuestion) => Promise<void>;
  close: () => void;
}) {
  const t = useT();
  const [v, set] = useState(start);
  const change = useRequestChange(detail, save);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    change.mutate(v, { onSuccess: close });
  };
  return (
    <form className="flex flex-col gap-3" onSubmit={submit}>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("requestPage.question")}</span>
        <textarea
          className="field min-h-20"
          required
          autoFocus
          maxLength={600}
          value={v.question}
          onChange={(e) => set({ ...v, question: e.target.value })}
        />
      </label>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="flex min-w-0 flex-col gap-1.5">
          <span className="label">{t("requestPage.person")}</span>
          <EntitySelect
            kind="member"
            noneLabel={t("requestPage.nobody")}
            value={v.member_id}
            hints={start.member_id ? { [start.member_id]: start.who } : undefined}
            onChange={(member_id) => set({ ...v, member_id, who: "" })}
          />
        </label>
        {!v.member_id && (
          <label className="flex min-w-0 flex-col gap-1.5">
            <span className="label">{t("requestPage.who")}</span>
            <input
              className="field"
              maxLength={200}
              value={v.who}
              onChange={(e) => set({ ...v, who: e.target.value })}
            />
          </label>
        )}
      </div>
      <ErrorNote error={change.error} />
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={change.isPending || !v.question.trim()}>
          {t("work.elementpage.save")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {t("work.elementpage.cancel")}
        </button>
      </span>
    </form>
  );
}

function Answer({ detail, x, close }: { detail: ElementDetail; x: RequestQuestion; close: () => void }) {
  const t = useT();
  const [text, write] = useState(x.answer ?? "");
  const change = useRequestChange(detail, (answer: string) => requestQuestionsApi.answer(x.id, answer));
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        change.mutate(text, { onSuccess: close });
      }}
    >
      <textarea
        className="field min-h-20"
        aria-label={t("requestPage.answerTo", { question: x.question })}
        autoFocus
        maxLength={2000}
        value={text}
        onChange={(e) => write(e.target.value)}
      />
      <ErrorNote error={change.error} />
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={change.isPending || (!text.trim() && !x.answered_at)}>
          {t("work.elementpage.save")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {t("work.elementpage.cancel")}
        </button>
      </span>
    </form>
  );
}

function Row({
  detail,
  x,
  edit,
  first = false,
}: {
  detail: ElementDetail;
  x: RequestQuestion;
  edit: boolean;
  /** La domanda che si porta in vista a chi arriva per rispondere. */ first?: boolean;
}) {
  const t = useT();
  const [mode, setMode] = useState<"" | "answer" | "change">("");
  const drop = useRequestChange(detail, () => requestQuestionsApi.drop(x.id));
  const close = () => setMode("");
  const answered = !!x.answered_at;
  const quiet = "min-h-6 text-[12.5px] text-accent underline";
  return (
    <li
      className="flex flex-col gap-2 border-b border-hair py-2.5"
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
            <span className="text-[12.5px] text-muted">
              {answered
                ? t("requestPage.answered", { who: x.answered_by ?? "", date: date(x.answered_at) })
                : x.mine
                  ? t("summary.mine")
                  : x.who
                    ? t("summary.who", { who: x.who })
                    : t("requestPage.whoMissing")}
            </span>
          </span>
          {mode === "" && (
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
                <button type="button" className={answered ? quiet : "btn"} onClick={() => setMode("answer")}>
                  {t(answered ? "whatIsAsked.edit" : "requestPage.answer")}
                </button>
              )}
            </span>
          )}
        </div>
      )}
      {mode === "answer" && <Answer detail={detail} x={x} close={close} />}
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
  // Le domande arrivano dopo la pagina: chi è venuto per rispondere si porta qui quando ci sono.
  useEffect(() => {
    if (loaded && cameForQuestions())
      document
        .querySelector(`[data-rimedio="${questionsTarget["data-rimedio"]}"]`)
        ?.scrollIntoView({ block: "center" });
  }, [loaded]);
  if (!q || (q.items.length === 0 && !q.can_edit)) return null;
  const open = q.items.filter((x) => !x.answered_at);
  const done = q.items.filter((x) => x.answered_at);
  const first = open.find((x) => x.mine) ?? open[0];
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
      {open.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0">
          {open.map((x) => (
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
