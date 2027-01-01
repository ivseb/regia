import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, type ElementDetail, type GateResult, type TransitionView } from "../../api";
import { primaryFirst } from "../../lib/transitions";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { RemedyButton, type Remedy } from "../../components/Remedy";

// aria-describedby è un elenco di id separati da spazi: «In esecuzione» non può finire
// nell'id così com'è, o il motivo del blocco non arriva ai lettori di schermo.
const gateId = (to: string) => `gate-${to.replace(/\s+/g, "-")}`;

export function Transitions({ detail, onDone }: { detail: ElementDetail; onDone: () => void }) {
  const tr = useT();
  const [pending, setPending] = useState<TransitionView | null>(null);
  // Controlli di conferma non superati (gate «warn», es. budget non approvato all'avvio): si chiede prima.
  const [confirming, setConfirming] = useState<TransitionView | null>(null);
  const [comment, setComment] = useState("");
  const warningsOf = (tv: TransitionView) =>
    (tv.gates as (GateResult & { warning?: boolean; remedy?: Remedy | null })[]).filter((g) => g.warning);
  const start = (tv: TransitionView) => (tv.comment_required ? setPending(tv) : run.mutate(tv));
  const run = useMutation({
    mutationFn: (t: TransitionView) => api.transition(detail.element.id, t.to, comment),
    onSuccess: () => {
      setPending(null);
      setComment("");
      onDone();
    },
  });
  if (detail.transitions.length === 0) return null;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-2">
        {primaryFirst(detail.transitions).map((t, i) => {
          const blocked = t.blocked.length > 0;
          // Il principale è il passaggio in avanti nel percorso (non «Rimanda» o «Respingi»); se è bloccato
          // non si promuove un'alternativa.
          const primary = i === 0 && !blocked && t.forward !== false;
          // I passaggi indietro o di uscita («Rimanda», «Respingi», «Sospendi») restano raggiungibili ma discreti.
          const quiet = t.forward === false;
          return (
            <button
              key={t.to}
              className={`btn touch-44 ${primary ? "btn-primary" : quiet ? "btn-quiet" : ""}`}
              disabled={run.isPending || blocked}
              aria-describedby={blocked ? gateId(t.to) : undefined}
              title={blocked ? t.blocked.join("; ") : undefined}
              onClick={() => (warningsOf(t).length > 0 ? setConfirming(t) : start(t))}
            >
              {t.label}
            </button>
          );
        })}
      </div>
      {detail.transitions.some((t) => t.blocked.length > 0) && (
        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[12.5px]">
          {detail.transitions
            .filter((t) => t.blocked.length > 0)
            .map((t) => {
              // Ogni controllo non superato con il suo rimedio; senza i dettagli, il solo testo.
              const failed = (t.gates as (GateResult & { remedy?: Remedy | null })[]).filter(
                (g) => !g.passed && g.message,
              );
              return (
                <li key={t.to} id={gateId(t.to)} className="text-muted">
                  <span className="font-semibold text-fg">{t.label}</span>:{" "}
                  {failed.length === 0
                    ? t.blocked.join("; ")
                    : failed.map((g, i) => (
                        <span key={g.key + i} className="inline">
                          {i > 0 && "; "}
                          {g.message}{" "}
                          <RemedyButton
                            remedy={g.remedy}
                            gateKey={g.key}
                            elementKey={detail.element.key || detail.element.id}
                          />
                        </span>
                      ))}
                </li>
              );
            })}
        </ul>
      )}
      {confirming && (
        <div
          role="alertdialog"
          aria-labelledby="conferma-passaggio"
          className="flex flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="conferma-passaggio"
        >
          <p id="conferma-passaggio" className="m-0 font-semibold">
            {tr("budgetCheck.confirmTitle", { step: confirming.label })}
          </p>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
            {warningsOf(confirming).map((g) => (
              <li key={g.key}>
                {g.message}{" "}
                <RemedyButton remedy={g.remedy} gateKey={g.key} elementKey={detail.element.key || detail.element.id} />
              </li>
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={run.isPending}
              onClick={() => {
                const tv = confirming;
                setConfirming(null);
                start(tv);
              }}
            >
              {tr("budgetCheck.confirmGo")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setConfirming(null)}>
              {tr("budgetCheck.confirmBack")}
            </button>
          </div>
        </div>
      )}
      {pending && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            run.mutate(pending);
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{tr("work.elementsections.reasonFor", { label: pending.label })}</span>
            <textarea
              className="field min-h-20"
              required
              value={comment}
              onChange={(e) => setComment(e.target.value)}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={run.isPending}>
              {tr("work.elementsections.confirm")}
            </button>
            <button type="button" className="btn" onClick={() => setPending(null)}>
              {tr("work.elementsections.cancel")}
            </button>
          </div>
        </form>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}
