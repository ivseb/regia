// Portale: le domande che aspettano una risposta da chi guarda. Sono i chiarimenti chiesti a chi ha aperto la richiesta e
// le domande aperte affidate a una persona: chi risponde le vede insieme e nello stesso modo, in home e sulla richiesta.
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { reportApi, type PortalRequest } from "../../api/reportApi";
import { requestQuestionsApi, type QuestionForMe } from "../../api/requestQuestionsApi";
import { ErrorNote, ago } from "../../components/ui";
import { useT } from "../../i18n/react";

/** Le richieste con domande affidate a chi guarda; il server lascia fuori quelle che non può vedere. */
export function useQuestionsForMe() {
  return useQuery({
    queryKey: ["portal", "questions"],
    queryFn: async () => (await requestQuestionsApi.mine()).items,
    staleTime: 15_000,
  });
}

type Asked = Omit<QuestionForMe, "asked_by"> & {
  asked_by?: string;
  canAnswer: boolean;
  send: (text: string) => Promise<unknown>;
};

const entrusted = (x: QuestionForMe): Asked => ({
  ...x,
  canAnswer: true,
  send: (text) => requestQuestionsApi.answer(x.id, text),
});

/** Dopo l'ultima risposta il riquadro sparisce: resta scritto a chi è arrivata. */
function Thanks({ to }: { to: string }) {
  const t = useT();
  return (
    <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]" data-testid="portale-risposta-inviata">
      {to ? t("portal.chiarimento.open.sent", { name: to }) : t("portal.chiarimento.open.sentNobody")}
    </p>
  );
}

function AnswerForm({
  x,
  refKey,
  onSent,
  onCancel,
}: {
  x: Asked;
  refKey: string;
  onSent: (to: string) => void;
  onCancel?: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [text, setText] = useState("");
  const m = useMutation({
    mutationFn: () => x.send(text.trim()),
    onSuccess: () => {
      onSent(x.asked_by ?? "");
      for (const queryKey of [["portal-request", refKey], ["portal"], ["todo"]])
        void qc.invalidateQueries({ queryKey });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (text.trim()) m.mutate();
  };
  return (
    <form className="flex flex-col gap-2" aria-label={x.question} onSubmit={submit}>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("portal.chiarimento.open.label")}</span>
        <textarea
          className="field min-h-20"
          required
          autoFocus={!!onCancel}
          maxLength={2000}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </label>
      <span className="text-[12.5px] text-muted">
        {x.asked_by ? t("portal.chiarimento.open.to", { name: x.asked_by }) : t("portal.chiarimento.open.toTeam")}
      </span>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={m.isPending || !text.trim()}>
          {t("portal.chiarimento.open.send")}
        </button>
        {onCancel && (
          <button type="button" className="btn touch-44" onClick={onCancel}>
            {t("portal.chiedi.cancel")}
          </button>
        )}
      </div>
      <ErrorNote error={m.error} />
    </form>
  );
}

/** La domanda, chi l'ha fatta e il campo per rispondere; in home (`folded`) il campo si apre con «Rispondi». */
function Question({
  x,
  refKey,
  folded = false,
  onSent,
}: {
  x: Asked;
  refKey: string;
  folded?: boolean;
  onSent: (to: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(!folded);
  return (
    <div className={`flex flex-col gap-2 ${folded ? "" : "max-w-2xl"}`} data-testid="portale-domanda">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div className="flex min-w-0 flex-1 basis-60 flex-col gap-1">
          <blockquote className="m-0 text-[15px] break-words whitespace-pre-wrap">{x.question}</blockquote>
          <span className="text-[12.5px] text-muted">
            {x.asked_by
              ? t("portal.chiarimento.open.by", { name: x.asked_by, when: ago(x.asked_at) })
              : t("portal.chiarimento.open.byNobody", { when: ago(x.asked_at) })}
          </span>
        </div>
        {!open && (
          <button
            type="button"
            className="btn btn-primary touch-44"
            aria-label={t("portal.home.answerTo", { question: x.question })}
            onClick={() => setOpen(true)}
          >
            {t("portal.home.answer")}
          </button>
        )}
      </div>
      {!x.canAnswer ? (
        <span className="text-[13px]">{t("portal.chiarimento.open.readOnly")}</span>
      ) : (
        open && (
          <AnswerForm x={x} refKey={refKey} onSent={onSent} onCancel={folded ? () => setOpen(false) : undefined} />
        )
      )}
    </div>
  );
}

/** Il riquadro delle domande di una richiesta, in cima alla pagina: prima i chiarimenti, poi quelle affidate a chi guarda. */
function QuestionsBox({ refKey, asked }: { refKey: string; asked: Asked[] }) {
  const t = useT();
  const [sentTo, setSentTo] = useState<string | null>(null);
  if (asked.length === 0) return sentTo === null ? null : <Thanks to={sentTo} />;
  const title = t("portal.chiarimento.open.title", { count: asked.length });
  return (
    <section
      aria-label={title}
      className="flex flex-col gap-4 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4"
      data-testid="portale-domande"
    >
      <div>
        {asked.some((x) => x.canAnswer) && <span className="label text-muted">{t("portal.chiarimento.nextAsk")}</span>}
        <h2 className="m-0 text-[17px] font-bold">{title}</h2>
      </div>
      {asked.map((x) => (
        <Question key={x.id} x={x} refKey={refKey} onSent={setSentTo} />
      ))}
    </section>
  );
}

const questionsOn = (items: ReturnType<typeof useQuestionsForMe>["data"], refKey: string) =>
  (items ?? []).filter((i) => i.key === refKey).flatMap((i) => i.questions);

/** Le domande sulla pagina della richiesta nel portale. */
export function OpenQuestions({ r }: { r: PortalRequest }) {
  const mine = questionsOn(useQuestionsForMe().data, r.key);
  const clarifications = r.clarifications
    .filter((c) => c.kind === "ask" && !c.answered_at)
    .map((c) => ({
      ...c,
      canAnswer: r.can_answer,
      send: (text: string) => reportApi.answerClarification(c.id, text),
    }));
  return <QuestionsBox refKey={r.key} asked={[...clarifications, ...mine.map(entrusted)]} />;
}

/**
 * Chi entra solo dal portale e vede una richiesta che lì non è fra le sue: ne legge il titolo e risponde alle domande che
 * gli hanno affidato. Il resto della richiesta non glielo mostra.
 */
export function QuestionsOnly({ refKey, title }: { refKey: string; title: string }) {
  const t = useT();
  const mine = questionsOn(useQuestionsForMe().data, refKey);
  return (
    <div className="flex max-w-3xl flex-col gap-4 px-4 py-6 md:px-7" data-testid="portale-solo-domande">
      <header className="flex flex-col gap-1">
        <span className="font-mono text-[12px] text-muted">{refKey}</span>
        <h1 className="m-0 text-[24px] font-bold break-words">{title}</h1>
        <p className="m-0 text-[13px] text-muted">{t("portal.chiarimento.open.onlyQuestions")}</p>
      </header>
      <QuestionsBox refKey={refKey} asked={mine.map(entrusted)} />
      <Link to="/portal" className="touch-44 inline-flex items-center self-start text-accent underline">
        {t("work.portal.backToPortal")}
      </Link>
    </div>
  );
}

/** In home: una voce per richiesta con le sue domande; si risponde da qui, e dopo l'ultima risposta la voce sparisce. */
export function QuestionsHome() {
  const t = useT();
  const items = useQuestionsForMe().data ?? [];
  const [sentTo, setSentTo] = useState<string | null>(null);
  if (items.length === 0) return sentTo === null ? null : <Thanks to={sentTo} />;
  const count = items.reduce((n, i) => n + i.questions.length, 0);
  const title = t("portal.chiarimento.open.title", { count });
  return (
    <section
      id="domande-portale"
      tabIndex={-1}
      className="ux-panel ux-wait flex scroll-mt-20 flex-col gap-2"
      aria-label={title}
      data-testid="portale-domande-home"
    >
      <h2 className="ux-signal m-0">{title}</h2>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((i) => (
          <li key={i.key} className="flex flex-col gap-3 border-t border-hair py-3" aria-label={i.key}>
            <Link
              to="/portal/requests/$key"
              params={{ key: i.key }}
              className="flex items-baseline gap-2 text-fg no-underline hover:underline"
            >
              <span className="shrink-0 font-mono text-[12px] text-accent">{i.key}</span>
              <span className="min-w-0 text-[15px] font-semibold break-words">{i.title}</span>
            </Link>
            {i.questions.map((x) => (
              <Question key={x.id} x={entrusted(x)} refKey={i.key} folded onSent={setSentTo} />
            ))}
          </li>
        ))}
      </ul>
    </section>
  );
}
