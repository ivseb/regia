// Portale: i documenti da scrivere (esito dell'ondata 6 §5, internal/api/portale_documenti.go). Chi il piano
// documentale indica come autore, per esempio la referente di business per i requisiti di business, scrive qui la
// sola pagina del suo documento: la legge, la scrive con l'editor a blocchi, salva le versioni e la manda in
// revisione. Non vede lo spazio dei documenti né le altre pagine. Il blocco dell'editor è lo stesso della Knowledge:
// chi lavora sulla pagina dall'interno vede che la referente sta scrivendo.
import { useCallback, useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../api";
import type { Lock } from "../knowledgeApi";
import { PageMarkdown } from "../kbMarkdown";
import { portaleDocumentiApi, type AuthorDoc, type AuthorPage, type ReviewStep } from "../portaleDocumentiApi";
import { ErrorNote, Loading, SectionTitle, date, useInvioUnico } from "../ui";
import { useT } from "../i18n/react";
import { fmtTime } from "../i18n/format";
import { BlockEditor } from "./KnowledgeBlocks";
import { RemindApproval, WithdrawApproval } from "./RitiraApprovazione";

const LIST_KEY = ["portale", "documenti"];

/** Stato del documento in parole semplici, per l'elenco e per la pagina. */
function useStatusLine() {
  const t = useT();
  return (d: Pick<AuthorDoc, "status" | "state_category" | "controlled">) => {
    if (!d.controlled && d.status === "accepted")
      return { text: t("portale.documenti.stato.completato"), tone: "text-ok" };
    if (d.controlled && d.state_category === "in_progress")
      return { text: t("portale.documenti.stato.inRevisione"), tone: "text-accent" };
    if (d.controlled && d.state_category === "done")
      return { text: t("portale.documenti.stato.approvato"), tone: "text-ok" };
    // Approvato e riaperto: la versione approvata resta in vigore mentre si scrive la successiva.
    if (d.status === "accepted") return { text: t("portale.documenti.stato.nuovaVersione"), tone: "text-flag" };
    return { text: t("portale.documenti.stato.daScrivere"), tone: "text-flag" };
  };
}

/** I documenti in vista nella casa del portale; gli altri dietro «Mostra tutti (N)». */
const DOCS_IN_VIEW = 3;

/** «Documenti da scrivere» nella casa del portale: compare solo a chi è autore di qualche documento del piano. */
export function DocumentiDaScrivere() {
  const t = useT();
  const status = useStatusLine();
  const q = useQuery({ queryKey: LIST_KEY, queryFn: portaleDocumentiApi.list, staleTime: 15_000 });
  const [all, setAll] = useState(false);
  // Prima quelli ancora da scrivere o in corso, poi i completati (a parità resta l'ordine del piano).
  const items = [...(q.data?.items ?? [])].sort(
    (a, b) => Number(a.status === "accepted") - Number(b.status === "accepted"),
  );
  if (items.length === 0) return null;
  const open = items.filter((d) => d.status !== "accepted").length;
  const shown = all ? items : items.slice(0, DOCS_IN_VIEW);
  return (
    <section
      className="flex flex-col gap-2"
      aria-label={t("portale.documenti.home.title")}
      data-testid="portale-documenti"
    >
      <SectionTitle
        aside={
          <span className="font-mono text-[11.5px] text-muted tabular" data-testid="portale-documenti-conto">
            {open === items.length ? items.length : t("portale.documenti.home.count", { open, total: items.length })}
          </span>
        }
      >
        {t("portale.documenti.home.title")}
      </SectionTitle>
      <p className="m-0 max-w-[70ch] text-[12.5px] text-muted">{t("portale.documenti.home.intro")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {shown.map((d) => {
          const s = status(d);
          return (
            <li key={d.key} className="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-hair py-2">
              <span className="flex min-w-0 flex-1 basis-56 flex-col">
                <span className="font-semibold break-words">{d.name}</span>
                <span className="text-[12.5px] text-muted break-words">
                  <span className="font-mono text-[12px]">{d.project.key}</span> {d.project.title}
                  {d.phase ? ` · ${t("portale.documenti.fase", { phase: d.phase })}` : ""}
                  {" · "}
                  <span className={`font-semibold ${s.tone}`}>{s.text}</span>
                </span>
              </span>
              <Link
                to="/portale/documenti/$key"
                params={{ key: d.key }}
                className={`btn touch-44 no-underline ${d.status === "pending" && d.state_category !== "in_progress" ? "btn-primary" : ""}`}
                aria-label={t("portale.documenti.home.openNamed", { name: d.name })}
              >
                {d.status === "pending" && d.state_category !== "in_progress"
                  ? t("portale.documenti.home.write")
                  : t("portale.documenti.home.open")}
              </Link>
            </li>
          );
        })}
      </ul>
      {items.length > DOCS_IN_VIEW && (
        <button
          type="button"
          className="touch-44 self-start text-[13px] text-accent underline md:min-h-0"
          aria-expanded={all}
          onClick={() => setAll(!all)}
        >
          {all ? t("portale.home.showFewer") : t("portale.documenti.home.showAll", { count: items.length })}
        </button>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// La pagina del documento

export function PortalDocumento({ docKey }: { docKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["portale", "documento", docKey],
    queryFn: () => portaleDocumentiApi.get(docKey),
    retry: false,
  });
  const [editing, setEditing] = useState(false);
  const [sent, setSent] = useState<"review" | "complete" | null>(null);
  const status = useStatusLine();
  const d = q.data;
  const refresh = (pg: AuthorPage) => {
    qc.setQueryData(["portale", "documento", docKey], pg);
    void qc.invalidateQueries({ queryKey: LIST_KEY });
  };
  useEffect(() => {
    if (d) document.title = `${d.doc.name} · Regia`;
    return () => {
      document.title = "Regia";
    };
  }, [d]);
  const s = d ? status(d.doc) : null;
  return (
    <div className="mx-auto max-w-4xl" data-testid="portale-documento">
      <header className="flex flex-col gap-2 px-4 pt-6 pb-4 md:px-7">
        <span className="font-mono text-[11.5px] text-muted">{t("portale.documenti.path")}</span>
        <h1 className="m-0 text-[30px] leading-[1.08] font-bold tracking-[-0.02em] break-words md:text-[34px]">
          {d ? d.doc.name : t("portale.documenti.title")}
        </h1>
        {d && (
          <p className="m-0 flex flex-wrap gap-x-3 gap-y-1 text-[13.5px] text-muted">
            <span>
              <span className="font-mono text-[12px]">{d.doc.project.key}</span> {d.doc.project.title}
            </span>
            {d.doc.phase && <span>{t("portale.documenti.fase", { phase: d.doc.phase })}</span>}
            <span className={`font-semibold ${s!.tone}`} data-testid="stato-documento">
              {s!.text}
            </span>
            <span className="tabular">{t("portale.documenti.versione", { n: d.doc.version })}</span>
          </p>
        )}
      </header>
      <div className="flex flex-col gap-5 px-4 pb-12 md:px-7">
        {!editing && (
          <Link to="/portale" className="self-start text-[13px]">
            {t("portale.documenti.back")}
          </Link>
        )}
        {q.isPending && <Loading />}
        {q.error &&
          (q.error instanceof ApiError && q.error.status === 404 ? (
            <p role="alert" className="m-0 border-l-[3px] border-flag pl-3">
              {t("portale.documenti.notFound")}
            </p>
          ) : (
            <ErrorNote error={q.error} />
          ))}
        {d && editing && (
          <Editor
            d={d}
            onDone={(pg) => {
              if (pg) refresh(pg);
              setEditing(false);
            }}
          />
        )}
        {d && !editing && (
          <Reader
            d={d}
            sent={sent}
            onEdit={() => (setSent(null), setEditing(true))}
            onChanged={(pg, what) => (refresh(pg), setSent(what))}
          />
        )}
      </div>
    </div>
  );
}

function Reader({
  d,
  sent,
  onEdit,
  onChanged,
}: {
  d: AuthorPage;
  sent: "review" | "complete" | null;
  onEdit: () => void;
  onChanged: (pg: AuthorPage, what: "review" | "complete") => void;
}) {
  const t = useT();
  const [comment, setComment] = useState("");
  const send = useInvioUnico({
    mutationFn: () => portaleDocumentiApi.review(d.doc.key, comment.trim()),
    onSuccess: (pg) => onChanged(pg, "review"),
  });
  const complete = useInvioUnico({
    mutationFn: () => portaleDocumentiApi.complete(d.doc.key),
    onSuccess: (pg) => onChanged(pg, "complete"),
  });
  const doc = d.doc;
  const inReview = doc.controlled && doc.state_category === "in_progress";
  const lr = d.last_review;
  const rejected =
    !inReview && lr && lr.status !== "approved" && lr.status !== "pending"
      ? lr.steps.find((st) => st.decision === "rejected" || st.decision === "deferred")
      : undefined;
  const approvers = doc.approvers.join(", ");
  const otherLock = d.lock && !d.lock.mine ? d.lock : null;
  // Si manda in revisione dalla bozza: anche la nuova versione di un documento già approvato (il deliverable
  // resta «accettato» finché vale la versione approvata, quindi conta la fase della pagina).
  const canSendHere =
    doc.controlled && !inReview && doc.state_category !== "done" && doc.state_category !== "cancelled";
  return (
    <>
      {sent && (
        <p role="status" className="m-0 border-l-[3px] border-ok pl-3 text-[14.5px]" data-testid="documento-inviato">
          {sent === "review"
            ? t("portale.documenti.sentDone", { approvers: approvers || t("portale.documenti.chiApprova") })
            : t("portale.documenti.completedDone")}
        </p>
      )}
      {!sent && <Situation d={d} inReview={inReview} rejected={rejected} />}
      {/* Chi l'ha mandato in revisione può sollecitare chi non risponde o ritirare la richiesta (L9). */}
      {inReview && lr && lr.status === "pending" && (lr.can_remind || lr.can_withdraw || lr.due_at) && (
        <FirmaDelDocumento lr={lr} />
      )}
      {otherLock && <LockNote lock={otherLock} />}
      <section className="flex flex-col gap-2" aria-label={t("portale.documenti.testo")}>
        <SectionTitle>{t("portale.documenti.testo")}</SectionTitle>
        <article className="min-w-0 border border-rule p-4 break-words" data-testid="testo-documento">
          {d.body.trim() ? (
            <PageMarkdown text={d.body} />
          ) : (
            <p className="m-0 text-muted">{t("portale.documenti.vuoto")}</p>
          )}
        </article>
        {d.approved && (
          <p className="m-0 text-[12.5px] text-muted">
            {t("portale.documenti.inVigore", { n: d.approved.version, date: date(d.approved.approved_at) })}
          </p>
        )}
      </section>
      {(d.can_edit || canSendHere || d.can_complete || d.blocked.length > 0 || send.error || complete.error) && (
        <section className="flex flex-col gap-3 border-t border-rule pt-4" aria-label={t("portale.documenti.azioni")}>
          <div className="flex flex-wrap gap-2">
            {d.can_edit && (
              <button
                type="button"
                className={`btn touch-44 ${!d.can_send || doc.version < 2 ? "btn-primary" : ""}`}
                onClick={onEdit}
              >
                {doc.version < 2 ? t("portale.documenti.scrivi") : t("portale.documenti.modifica")}
              </button>
            )}
            {canSendHere && (
              <button
                type="button"
                className="btn btn-primary touch-44"
                disabled={!d.can_send || doc.version < 2 || send.isPending}
                onClick={() => send.mutate()}
                data-testid="manda-in-revisione"
              >
                {t("portale.documenti.manda")}
              </button>
            )}
            {d.can_complete && (
              <button
                type="button"
                className="btn btn-primary touch-44"
                disabled={complete.isPending}
                onClick={() => complete.mutate()}
              >
                {t("portale.documenti.completa")}
              </button>
            )}
          </div>
          {canSendHere && doc.version >= 2 && d.can_send && (
            <label className="flex max-w-2xl flex-col gap-1">
              <span className="label">{t("portale.documenti.commento")}</span>
              <textarea
                className="field min-h-[3.5rem]"
                maxLength={2000}
                value={comment}
                onChange={(e) => setComment(e.target.value)}
              />
              <span className="text-[12px] text-muted">{t("portale.documenti.commentoAiuto")}</span>
            </label>
          )}
          {canSendHere && doc.version < 2 && (
            <p className="m-0 text-[13px] text-muted">{t("portale.documenti.primaScrivi")}</p>
          )}
          {d.blocked.length > 0 && (
            <ul
              className="m-0 flex flex-col gap-1 border-l-[3px] border-flag pl-3 text-[13px]"
              aria-label={t("portale.documenti.bloccato")}
            >
              {d.blocked.map((b) => (
                <li key={b} className="list-none">
                  {b}
                </li>
              ))}
            </ul>
          )}
          <ErrorNote error={send.error ?? complete.error} />
        </section>
      )}
    </>
  );
}

/** Sollecito e ritiro della revisione, dal portale: gli stessi comandi dei cancelli (RitiraApprovazione.tsx). */
function FirmaDelDocumento({ lr }: { lr: NonNullable<AuthorPage["last_review"]> }) {
  const qc = useQueryClient();
  const done = () => {
    void qc.invalidateQueries({ queryKey: ["portale"] });
  };
  return (
    <div className="flex max-w-[70ch] flex-col gap-2 border-l-[3px] border-hair pl-3" data-testid="firma-del-documento">
      <RemindApproval
        request={{
          id: lr.id,
          stage: "",
          status: lr.status,
          amount_cents: null,
          requested_at: lr.requested_at,
          steps: [],
          can_remind: lr.can_remind,
          due_at: lr.due_at,
          overdue: lr.overdue,
          reminded_at: lr.reminded_at,
        }}
        onDone={done}
      />
      {lr.can_withdraw && (
        <div>
          <WithdrawApproval requestId={lr.id} kind="stage" onDone={done} />
        </div>
      )}
    </div>
  );
}

/** Dove sta il documento, in una frase: da scrivere, respinto con la nota, in revisione, approvato. */
function Situation({ d, inReview, rejected }: { d: AuthorPage; inReview: boolean; rejected?: ReviewStep }) {
  const t = useT();
  const doc = d.doc;
  const approvers = doc.approvers.join(", ") || t("portale.documenti.chiApprova");
  let text: string;
  let border = "border-accent";
  if (!doc.controlled)
    text =
      doc.status === "accepted" ? t("portale.documenti.sit.completato") : t("portale.documenti.sit.senzaApprovatori");
  else if (inReview) text = t("portale.documenti.sit.inRevisione", { approvers });
  else if (doc.state_category === "done")
    ((text = t("portale.documenti.sit.approvato", { n: doc.approved_version ?? doc.version })), (border = "border-ok"));
  else if (rejected)
    ((text = t("portale.documenti.sit.respinto", {
      who: rejected.decided_by ?? rejected.approver,
      date: date(rejected.decided_at),
    })),
      (border = "border-flag"));
  else if (doc.approved_version)
    text = t("portale.documenti.sit.nuovaVersione", { n: doc.approved_version, approvers });
  else text = t("portale.documenti.sit.daScrivere", { approvers });
  return (
    <div
      className={`flex max-w-[70ch] flex-col gap-1 border-l-[3px] ${border} pl-3`}
      data-testid="situazione-documento"
    >
      <p className="m-0 text-[14.5px]">{text}</p>
      {rejected?.comment && (
        <blockquote className="m-0 text-[14px] break-words italic" data-testid="nota-respinto">
          «{rejected.comment}»
        </blockquote>
      )}
    </div>
  );
}

function LockNote({ lock }: { lock: Lock }) {
  const t = useT();
  return (
    <p role="status" className="m-0 border-l-[3px] border-flag pl-3 text-[13.5px]">
      {t("portale.documenti.lock.altro", {
        name: lock.name,
        time: fmtTime(lock.expires_at, { hour: "2-digit", minute: "2-digit" }),
      })}
    </p>
  );
}

// ---------------------------------------------------------------------
// Editor: blocchi, nota della versione, blocco preso all'apertura e rinnovato ogni minuto, bozza locale.

type Draft = { body: string; base: number };
const draftKey = (key: string) => `regia.portale.bozza.${key}`;
function readDraft(key: string): Draft | null {
  try {
    const raw = localStorage.getItem(draftKey(key));
    return raw ? (JSON.parse(raw) as Draft) : null;
  } catch {
    return null;
  }
}
function writeDraft(key: string, d: Draft | null) {
  try {
    if (d) localStorage.setItem(draftKey(key), JSON.stringify(d));
    else localStorage.removeItem(draftKey(key));
  } catch {
    /* spazio del browser non disponibile: la bozza resta solo in memoria */
  }
}

function Editor({ d, onDone }: { d: AuthorPage; onDone: (pg?: AuthorPage) => void }) {
  const t = useT();
  const key = d.doc.key;
  const base = d.doc.version;
  const [draft] = useState(() => {
    const x = readDraft(key);
    return x && x.base === base && x.body !== d.body ? x : null;
  });
  const [body, setBody] = useState(draft?.body ?? d.body);
  const [note, setNote] = useState("");
  const [lock, setLock] = useState<{ lock: Lock | null; taken: boolean } | null>(null);
  const takeLock = useCallback(
    async (force = false) => {
      try {
        setLock(await portaleDocumentiApi.lock(key, force));
      } catch {
        /* senza blocco si scrive lo stesso: il salvataggio controlla */
      }
    },
    [key],
  );
  useEffect(() => {
    void takeLock();
    const iv = window.setInterval(() => setLock((l) => (l?.taken ? (void takeLock(), l) : l)), 60_000);
    const onUnload = () => portaleDocumentiApi.unlockKeepalive(key);
    window.addEventListener("pagehide", onUnload);
    return () => {
      window.clearInterval(iv);
      window.removeEventListener("pagehide", onUnload);
      portaleDocumentiApi.unlockKeepalive(key);
    };
  }, [key, takeLock]);
  useEffect(() => {
    if (body === d.body) return;
    const tm = window.setTimeout(() => writeDraft(key, { body, base }), 400);
    return () => window.clearTimeout(tm);
  }, [body, d.body, key, base]);
  const save = useInvioUnico({
    mutationFn: () => portaleDocumentiApi.save(key, { body, note: note.trim(), base_version: base }),
    onSuccess: (pg) => {
      writeDraft(key, null);
      onDone(pg);
    },
  });
  const locked = save.error instanceof ApiError && save.error.code === "page.locked";
  const held = lock && !lock.taken && lock.lock ? lock.lock : null;
  return (
    <section
      className="flex flex-col gap-4"
      aria-label={t("portale.documenti.editor.title")}
      data-testid="editor-documento"
    >
      <p className="m-0 max-w-[70ch] text-[14px] text-muted">{t("portale.documenti.editor.intro")}</p>
      {draft && (
        <p role="status" className="m-0 border-l-[3px] border-accent pl-3 text-[13.5px]">
          {t("portale.documenti.editor.bozzaRipresa")}
        </p>
      )}
      {held && (
        <div role="alert" className="flex flex-wrap items-center gap-3 border-l-[3px] border-flag pl-3 text-[13.5px]">
          <span>
            {t("portale.documenti.lock.altro", {
              name: held.name,
              time: fmtTime(held.expires_at, { hour: "2-digit", minute: "2-digit" }),
            })}
          </span>
          <button type="button" className="btn touch-44" onClick={() => void takeLock(true)}>
            {t("portale.documenti.lock.subentra")}
          </button>
        </div>
      )}
      <div className="min-w-0 border border-rule p-2 md:p-3">
        <BlockEditor
          value={body}
          onChange={setBody}
          members={[]}
          upload={async () => null}
          onSave={() => save.mutate()}
          plain
        />
      </div>
      <label className="flex max-w-2xl flex-col gap-1">
        <span className="label">{t("portale.documenti.editor.nota")}</span>
        <input
          className="field"
          maxLength={500}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder={t("portale.documenti.editor.notaEsempio")}
        />
      </label>
      <ErrorNote error={save.error} />
      {locked && (
        <button
          type="button"
          className="btn touch-44 self-start"
          onClick={() => void takeLock(true).then(() => save.reset())}
        >
          {t("portale.documenti.lock.subentra")}
        </button>
      )}
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={save.isPending}
          onClick={() => save.mutate()}
          data-testid="salva-documento"
        >
          {t("portale.documenti.editor.salva")}
        </button>
        <button
          type="button"
          className="btn touch-44"
          onClick={() => {
            writeDraft(key, null);
            onDone();
          }}
        >
          {t("portale.documenti.editor.annulla")}
        </button>
      </div>
    </section>
  );
}
