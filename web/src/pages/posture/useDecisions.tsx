// Le decisioni prese dalla sintesi: si vedono subito, partono dopo qualche secondo e fino ad allora si annullano. Chi
// chiude la pagina prima ha comunque deciso: la risposta parte all'uscita.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { postureApi, responsible, type AskKind, type Waiver, type WaiverAnswer } from "./model";
import { useT } from "../../i18n/react";
import { giorno } from "../devsecops/parts";

const UNDO_MS = 6000;
type Waiting = { id: string; answer: WaiverAnswer; timer: number };
type Toast = { text: string; undo?: boolean } | null;

export type Decisions = {
  /** Che cosa si è appena fatto, per ogni voce: resta scritto finché il server non risponde. */
  marks: Record<string, string>;
  toast: Toast;
  error: unknown;
  undo: () => void;
  decide: (w: Waiver, answer: WaiverAnswer) => void;
  ask: (kind: AskKind, target: string, who: string, message?: string) => void;
  /** Un'azione che parte subito: `label` compare al posto dei pulsanti. */
  act: (id: string, label: string, run: () => Promise<unknown>, toast?: string) => void;
};

export function useDecisions(): Decisions {
  const t = useT();
  const qc = useQueryClient();
  const [marks, setMarks] = useState<Record<string, string>>({});
  const [toast, setToast] = useState<Toast>(null);
  const [error, setError] = useState<unknown>(null);
  const waiting = useRef<Waiting | null>(null);

  const mark = (id: string, label: string | null) =>
    setMarks((m) => {
      const next = { ...m };
      if (label === null) delete next[id];
      else next[id] = label;
      return next;
    });
  const act = useCallback(
    (id: string, label: string, run: () => Promise<unknown>, text?: string) => {
      setError(null);
      mark(id, label);
      run()
        .then(async () => {
          if (text) setToast({ text });
          await Promise.all([
            qc.invalidateQueries({ queryKey: ["posture"] }),
            qc.invalidateQueries({ queryKey: ["reach"] }),
            qc.invalidateQueries({ queryKey: ["vuln"] }),
            qc.invalidateQueries({ queryKey: ["todo"] }),
          ]);
        })
        .catch((e: unknown) => {
          setToast(null);
          setError(e);
        })
        // Con l'elenco riletto la voce dice da sé a che punto è.
        .finally(() => mark(id, null));
    },
    [qc],
  );
  const send = useCallback(
    (id: string, label: string, answer: WaiverAnswer) =>
      act(id, label, async () => {
        const r = await postureApi.decide(id, answer);
        setToast({
          text:
            r.status === "pending" && r.waiting.length
              ? t("posture.d.toastPartial", { names: r.waiting.join(", ") })
              : t("posture.d.toastSaved"),
        });
      }),
    [act, t],
  );
  const labels = useRef<Record<string, string>>({});
  const flush = useCallback(() => {
    const w = waiting.current;
    if (!w) return;
    window.clearTimeout(w.timer);
    waiting.current = null;
    send(w.id, labels.current[w.id] ?? "", w.answer);
  }, [send]);

  const decide = useCallback(
    (w: Waiver, answer: WaiverAnswer) => {
      flush();
      setError(null);
      const date = giorno(answer.until || w.until);
      const names = w.then.join(", ");
      const label = !answer.accept
        ? t("posture.d.rejected")
        : names
          ? t("posture.d.acceptedPart", { names })
          : t("posture.d.accepted", { date });
      labels.current[w.id] = label;
      // Chi amministra decide al posto di altri: il motivo si chiede subito, quindi non c'è un'attesa da annullare.
      if (w.by_admin) return send(w.id, label, answer);
      mark(w.id, label);
      setToast({
        text: !answer.accept
          ? t("posture.d.toastRejected", { app: w.application.title })
          : names
            ? t("posture.d.toastAcceptedPart", { app: w.application.title, date, names })
            : t("posture.d.toastAccepted", { app: w.application.title, date }),
        undo: true,
      });
      waiting.current = { id: w.id, answer, timer: window.setTimeout(flush, UNDO_MS) };
    },
    [flush, send, t],
  );
  const undo = useCallback(() => {
    const w = waiting.current;
    if (!w) return;
    window.clearTimeout(w.timer);
    waiting.current = null;
    mark(w.id, null);
    setToast({ text: t("posture.d.toastRestored") });
  }, [t]);
  const ask = useCallback(
    (kind: AskKind, target: string, who: string, message = "") =>
      act(
        target,
        who ? t("posture.d.askedNow", { name: who }) : t("posture.d.askedPlain"),
        () => postureApi.ask(kind, target, message),
        kind === "waiver" ? t("posture.w.askSent") : undefined,
      ),
    [act, t],
  );

  useEffect(() => {
    if (!toast || toast.undo) return;
    const timer = window.setTimeout(() => setToast(null), 5000);
    return () => window.clearTimeout(timer);
  }, [toast]);
  const last = useRef(flush);
  useEffect(() => {
    last.current = flush;
  }, [flush]);
  useEffect(() => {
    const leave = () => {
      const w = waiting.current;
      if (!w) return;
      window.clearTimeout(w.timer);
      waiting.current = null;
      postureApi.decideOnLeave(w.id, w.answer);
    };
    window.addEventListener("pagehide", leave);
    return () => {
      window.removeEventListener("pagehide", leave);
      last.current();
    };
  }, []);
  return useMemo(
    () => ({ marks, toast, error, undo, decide, ask, act }),
    [marks, toast, error, undo, decide, ask, act],
  );
}

/** L'esito dell'ultima decisione, in basso, con «Annulla» finché si può. */
export function DecisionToast({ d }: { d: Decisions }) {
  const t = useT();
  return (
    <div
      role="status"
      className="pointer-events-none fixed inset-x-0 bottom-4 z-[70] flex justify-center px-4 max-md:bottom-20 print:hidden"
    >
      {d.toast && (
        <div className="pointer-events-auto flex max-w-full items-center gap-3 border border-rule bg-fg px-4 py-2.5 text-bg">
          <span className="min-w-0">{d.toast.text}</span>
          {d.toast.undo && (
            <button type="button" className="touch-44 shrink-0 font-semibold text-bg underline" onClick={d.undo}>
              {t("posture.d.undo")}
            </button>
          )}
        </div>
      )}
    </div>
  );
}

export const whoAnswers = (w: Waiver): string => w.requested_by || responsible(w.application);
