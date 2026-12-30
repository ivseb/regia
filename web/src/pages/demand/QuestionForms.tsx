// I due moduli delle domande aperte: fare una domanda, o cambiarla, e rispondere.
import { useState, type FormEvent } from "react";
import type { ElementDetail } from "../../api";
import { requestQuestionsApi, type NewQuestion, type RequestQuestion } from "../../api/requestQuestionsApi";
import { ErrorNote } from "../../components/ui";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";
import { useRequestChange } from "./requestPage";

/** La domanda e a chi si chiede: una persona dell'organizzazione, che riceve l'avviso, o un nome a parole. */
export function AskForm({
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

/** La risposta a una domanda aperta. */
export function AnswerForm({
  detail,
  x,
  close,
  cancel,
}: {
  detail: ElementDetail;
  x: RequestQuestion;
  close: () => void;
  cancel: () => void;
}) {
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
        <button type="button" className="btn" onClick={cancel}>
          {t("work.elementpage.cancel")}
        </button>
      </span>
    </form>
  );
}
