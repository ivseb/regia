// Portale del richiedente: le domande di chi segue la richiesta (C12), la risposta al rimando in bozza (C13),
// «Cosa ti chiederemo» (B2), «Segnala una correzione» (C15) e la richiesta che si segue da Regia (B10).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api, collab } from "../api";
import { reportApi, type Clarification, type DocAsk, type PortalRequest } from "../reportApi";
import { ErrorNote, SectionTitle, ago } from "../ui";
import { daScrivere } from "./portalPriorita";
import { useT } from "../i18n/react";

/** Aggiorna la pagina della richiesta e la home del portale dopo una domanda, una risposta o un passaggio. */
function useRefresh(refKey: string) {
  const qc = useQueryClient();
  return () => {
    void qc.invalidateQueries({ queryKey: ["portal-request", refKey] });
    void qc.invalidateQueries({ queryKey: ["portal"] });
  };
}

/** «Ti hanno chiesto…»: in cima alla pagina, con la domanda, chi l'ha fatta e il campo per rispondere. */
export function OpenQuestions({ r }: { r: PortalRequest }) {
  const t = useT();
  const refresh = useRefresh(r.key);
  const open = r.clarifications.filter((c) => c.kind === "ask" && !c.answered_at);
  if (open.length === 0) return null;
  return (
    <section
      aria-label={t("portale.chiarimento.open.title", { count: open.length })}
      className="flex flex-col gap-4 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4"
      data-testid="portale-domande"
    >
      <div>
        {r.can_answer && <span className="label text-muted">{t("portale.chiarimento.nextAsk")}</span>}
        <h2 className="m-0 text-[17px] font-bold">{t("portale.chiarimento.open.title", { count: open.length })}</h2>
      </div>
      {open.map((c) => (
        <Question key={c.id} c={c} canAnswer={r.can_answer} onDone={refresh} />
      ))}
    </section>
  );
}

function Question({ c, canAnswer, onDone }: { c: Clarification; canAnswer: boolean; onDone: () => void }) {
  const t = useT();
  const [text, setText] = useState("");
  const m = useMutation({
    mutationFn: () => reportApi.answerClarification(c.id, text.trim()),
    onSuccess: () => {
      setText("");
      onDone();
    },
  });
  return (
    <form
      className="flex max-w-2xl flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (text.trim()) m.mutate();
      }}
    >
      <blockquote className="m-0 text-[15px] whitespace-pre-wrap">{c.question}</blockquote>
      <span className="text-[12.5px] text-muted">
        {c.asked_by
          ? t("portale.chiarimento.open.by", { name: c.asked_by, when: ago(c.asked_at) })
          : t("portale.chiarimento.open.byNobody", { when: ago(c.asked_at) })}
      </span>
      {canAnswer ? (
        <>
          <label className="flex flex-col gap-1">
            <span className="label text-muted">{t("portale.chiarimento.open.label")}</span>
            <textarea
              className="field min-h-20"
              required
              maxLength={2000}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <span className="text-[12.5px] text-muted">
            {c.asked_by ? t("portale.chiarimento.open.to", { name: c.asked_by }) : t("portale.chiarimento.open.toTeam")}
          </span>
          <div>
            <button className="btn btn-primary min-h-[44px] md:min-h-0" disabled={m.isPending || !text.trim()}>
              {t("portale.chiarimento.open.send")}
            </button>
          </div>
          <ErrorNote error={m.error} />
        </>
      ) : (
        <span className="text-[13px]">{t("portale.chiarimento.open.readOnly")}</span>
      )}
    </form>
  );
}

/** Le domande già risposte (e quelle dei rimandi in bozza) restano sulla richiesta, con la risposta. */
export function QuestionHistory({ items }: { items: Clarification[] }) {
  const t = useT();
  const done = items.filter((c) => !!c.answered_at);
  if (done.length === 0) return null;
  return (
    <section
      className="flex flex-col gap-2"
      aria-label={t("portale.chiarimento.history.title")}
      data-testid="portale-domande-storia"
    >
      <SectionTitle>{t("portale.chiarimento.history.title")}</SectionTitle>
      <ol className="m-0 flex list-none flex-col gap-3 p-0">
        {done.map((c) => (
          <li key={c.id} className="flex flex-col gap-1 border-b border-hair pb-3">
            <span className="text-[12.5px] text-muted">
              {c.kind === "return"
                ? c.asked_by
                  ? t("portale.chiarimento.history.returned", { name: c.asked_by, when: ago(c.asked_at) })
                  : t("portale.chiarimento.history.returnedNobody", { when: ago(c.asked_at) })
                : c.asked_by
                  ? t("portale.chiarimento.history.asked", { name: c.asked_by, when: ago(c.asked_at) })
                  : t("portale.chiarimento.history.askedNobody", { when: ago(c.asked_at) })}
            </span>
            <span className="whitespace-pre-wrap">{c.question}</span>
            <span className="mt-1 text-[12.5px] text-muted">
              {c.answered_by
                ? t("portale.chiarimento.history.answer", { name: c.answered_by, when: ago(c.answered_at!) })
                : t("portale.chiarimento.history.answerNobody", { when: ago(c.answered_at!) })}
            </span>
            <span className="border-l-2 border-hair pl-3 whitespace-pre-wrap">{c.answer}</span>
          </li>
        ))}
      </ol>
    </section>
  );
}

/** C13: la richiesta è tornata in bozza con una domanda; si risponde (obbligatorio) e si reinvia, in un gesto solo. */
export function ReturnReply({ r, sendTo, onDone }: { r: PortalRequest; sendTo: string; onDone: () => void }) {
  const t = useT();
  const [text, setText] = useState("");
  const m = useMutation({
    mutationFn: async () => {
      await reportApi.answerReturn(r.key, text.trim());
      await api.transition(r.id, sendTo);
    },
    onSuccess: () => {
      setText("");
      onDone();
    },
  });
  return (
    <form
      className="flex max-w-2xl flex-col gap-2 border-l-2 border-flag pl-3"
      aria-label={t("portale.chiarimento.return.title")}
      data-testid="portale-risposta-rimando"
      onSubmit={(e) => {
        e.preventDefault();
        if (text.trim()) m.mutate();
      }}
    >
      <h3 className="m-0 text-[14px] font-semibold">{t("portale.chiarimento.return.title")}</h3>
      <p className="m-0 text-[13px] text-muted">{t("portale.chiarimento.return.hint")}</p>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("portale.chiarimento.return.label")}</span>
        <textarea
          className="field min-h-20"
          required
          maxLength={2000}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </label>
      {!text.trim() && (
        <p role="status" className="m-0 text-[13px] text-muted">
          {t("portale.chiarimento.return.needed")}
        </p>
      )}
      <div>
        <button className="btn btn-primary min-h-[44px] md:min-h-0" disabled={m.isPending || !text.trim()}>
          {t("portale.chiarimento.return.send")}
        </button>
      </div>
      <ErrorNote error={m.error} />
    </form>
  );
}

/** B2: i documenti del progetto collegato che la persona scrive o approva, con fase e stato. */
export function DocsToDo({ asks }: { asks: DocAsk[] }) {
  const t = useT();
  if (asks.length === 0) return null;
  const ready = asks.some(daScrivere);
  const title = t(ready ? "portale.azione.documenti" : "portale.chiarimento.docs.title");
  const status = (d: DocAsk) => {
    if (d.status === "accepted") return t("portale.chiarimento.docs.status.approved");
    if (d.status === "delivered" || d.page_category === "in_progress")
      return d.author ? t("portale.chiarimento.docs.status.inReview") : t("portale.chiarimento.docs.status.toApprove");
    return d.author ? t("portale.chiarimento.docs.status.toWrite") : t("portale.chiarimento.docs.status.notReady");
  };
  return (
    <section className="flex flex-col gap-2" aria-label={title} data-testid="portale-cosa-chiederemo">
      <SectionTitle>{title}</SectionTitle>
      <p className="m-0 max-w-[70ch] text-[13px] text-muted">
        {t(ready ? "portale.azione.ora" : "portale.chiarimento.docs.intro")}
      </p>
      <ul className="m-0 flex list-none flex-col p-0">
        {[...asks]
          .sort((a, b) => Number(daScrivere(b)) - Number(daScrivere(a)))
          .map((d, i) => (
            <li key={i} className="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-hair py-2.5">
              <span className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
                <span className="font-semibold break-words">{d.name}</span>
                <span className="text-[13px] text-muted">
                  {d.phase ? t("portale.chiarimento.docs.phase", { phase: d.phase }) : d.project}
                  {" · "}
                  {d.author && d.approver
                    ? t("portale.chiarimento.docs.role.both")
                    : d.author
                      ? t("portale.chiarimento.docs.role.author")
                      : t("portale.chiarimento.docs.role.approver")}
                </span>
                <span
                  className={`text-[13px] font-semibold ${d.status === "accepted" ? "text-ok" : daScrivere(d) ? "text-flag" : ""}`}
                >
                  {status(d)}
                </span>
              </span>
              {d.page_key && d.status !== "accepted" && (
                <Link
                  to="/portale/documenti/$key"
                  params={{ key: d.page_key }}
                  className={daScrivere(d) ? "btn btn-primary touch-44 no-underline" : "btn touch-44 no-underline"}
                  aria-label={t("portale.chiarimento.docs.openNamed", { name: d.name })}
                >
                  {t(daScrivere(d) ? "portale.azione.scrivi" : "portale.chiarimento.docs.open")}
                </Link>
              )}
            </li>
          ))}
      </ul>
    </section>
  );
}

/** C15: dalla presa in carico la richiesta non si modifica più; si segnala una correzione a chi la segue (un commento). */
export function CorrectionBox({ r }: { r: PortalRequest }) {
  const t = useT();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [sent, setSent] = useState(false);
  const m = useMutation({
    mutationFn: () => collab.addComment(r.key, `${t("portale.correggi.signal.head")}\n\n${text.trim()}`),
    onSuccess: () => {
      setSent(true);
      setOpen(false);
      setText("");
      void qc.invalidateQueries({ queryKey: ["comments", r.key] });
    },
  });
  if (sent) {
    return (
      <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]" data-testid="correzione-segnalata">
        {t("portale.correggi.signal.sent")}
      </p>
    );
  }
  if (!open) {
    return (
      <button
        type="button"
        className="btn min-h-[44px] self-start md:min-h-0"
        onClick={() => setOpen(true)}
        data-testid="correzione-apri"
      >
        {t("portale.correggi.signal.open")}
      </button>
    );
  }
  return (
    <form
      className="flex max-w-2xl flex-col gap-2 border-l-2 border-flag pl-3"
      aria-label={t("portale.correggi.signal.open")}
      onSubmit={(e) => {
        e.preventDefault();
        if (text.trim()) m.mutate();
      }}
    >
      <p className="m-0 text-[13px]">{t("portale.correggi.signal.hint")}</p>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("portale.correggi.signal.label")}</span>
        <textarea
          className="field min-h-16"
          required
          maxLength={2000}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary min-h-[44px] md:min-h-0" disabled={m.isPending || !text.trim()}>
          {t("portale.correggi.signal.send")}
        </button>
        <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setOpen(false)}>
          {t("portale.correggi.signal.cancel")}
        </button>
      </div>
      <ErrorNote error={m.error} />
    </form>
  );
}

/** B10: la richiesta non è del portale ma la persona la vede in Regia: lo dice e porta alla sua pagina. */
export function FromRegia({ refKey }: { refKey: string }) {
  const t = useT();
  return (
    <section
      className="flex max-w-[70ch] flex-col gap-2 border-l-4 border-accent py-1 pl-4"
      data-testid="portale-da-regia"
    >
      <h2 className="m-0 text-[17px] font-bold">{t("portale.chiarimento.fromRegia.title")}</h2>
      <p className="m-0 text-muted">{t("portale.chiarimento.fromRegia.text")}</p>
      <Link to="/e/$key" params={{ key: refKey }} className="btn btn-primary touch-44 self-start no-underline">
        {t("portale.chiarimento.fromRegia.open", { key: refKey })}
      </Link>
    </section>
  );
}
