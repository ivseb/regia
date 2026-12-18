// La decisione su un passo di approvazione, la stessa ovunque si legga il passo: la scheda Approvazioni
// (ElementSections.tsx), il budget in Finanza e «Budget e costi» della richiesta. Chi amministra l'organizzazione
// la trova sempre, d'ufficio: anche sul passo di altri e anche se l'approvazione l'ha chiesta lui.
import { useEffect, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import type { ElementDetail, Step } from "../api";
import { ErrorNote } from "../ui";
import { useT } from "../i18n/react";
import { lookup } from "../i18n/core";
import { CondizioniInput, emptyCondition } from "./comitati/CondizioniInput";
import type { ConditionInput } from "../comitatiApi";
import { dafareApi, type Decision } from "../dafareApi";

/**
 * Il passo tocca a chi guarda: lo decide da sé, oppure è tra chi decide ma ha chiesto lui l'approvazione e,
 * amministrando, lo decide d'ufficio. Il passo di altri si può decidere d'ufficio, ma non «tocca a te».
 */
export const isYourStep = (s: Step): boolean => s.can_decide && (!s.by_admin || !!s.not_you);

/** La richiesta di approvazione aperta che tocca a chi guarda. */
export const yourApproval = (detail: ElementDetail) =>
  detail.approvals.find((r) => r.status === "pending" && r.steps.some(isYourStep));

const decisionLabel = (d: string) => lookup(`lavoro.elementsections.decision.${d}`) ?? d;

/** La richiesta aperta che tocca ad altri e che chi amministra può decidere d'ufficio, con il passo in attesa. */
export function adminApproval(detail: ElementDetail) {
  for (const r of detail.approvals) {
    const step = r.status === "pending" ? r.steps.find((s) => s.can_decide && s.by_admin && !s.not_you) : undefined;
    if (step) return { request: r, step };
  }
  return undefined;
}

/** outcome: dice che cosa fanno «Rinvia» e «Respingi»; in Finanza no, perché un budget respinto torna in bozza. */
export function DecidiPasso({
  step,
  onDone,
  onOpen,
  outcome = true,
  conditions = true,
  subject = "stage_gate",
}: {
  step: Step;
  onDone: () => void;
  onOpen?: (open: boolean) => void;
  outcome?: boolean;
  /** «Con condizioni»: no se non c'è un elemento dove leggerle. */ conditions?: boolean;
  /** Di che approvazione si tratta: «Respingi la chiude: non si farà» vale solo per una richiesta (K15). */ subject?: string;
}) {
  const t = useT();
  const [mode, setMode] = useState<string | null>(null);
  useEffect(() => onOpen?.(mode !== null), [mode]); // eslint-disable-line react-hooks/exhaustive-deps
  const [text, setText] = useState("");
  // Le condizioni una per una, con chi le soddisfa (persona scelta) e la scadenza, anche fuori dalla
  // seduta (G12): senza responsabile vanno a chi ha chiesto l'approvazione.
  const [conds, setConds] = useState<ConditionInput[]>([emptyCondition()]);
  const decide = useMutation({
    mutationFn: (decision: string) =>
      dafareApi.decide(
        step.id,
        decision as Decision,
        text.trim(),
        decision === "approved_with_conditions" ? conds : undefined,
      ),
    onSuccess: () => {
      setMode(null);
      setText("");
      setConds([emptyCondition()]);
      onDone();
    },
  });
  // Sul passo di altri il perché lo legge chi avrebbe deciso; su un passo proprio resta nella storia.
  const why = step.by_admin ? t(step.not_you ? "separazione.byAdmin.why" : "separazione.byAdmin.reason") : undefined;
  const withConds = mode === "approved_with_conditions";
  return (
    <div data-decision className="flex flex-col gap-2">
      {step.on_behalf_of && (
        <p className="m-0 text-[12.5px] font-semibold text-flag">
          {t("sostituti.decide.onBehalf", { name: step.on_behalf_of })}
        </p>
      )}
      {step.by_admin && (
        <p className="m-0 max-w-2xl text-[12.5px] font-semibold text-flag" data-testid="passo-d-ufficio">
          {t(step.not_you ? `separazione.byAdmin.${step.not_you}` : "separazione.byAdmin")}
        </p>
      )}
      {!mode ? (
        <div className="flex flex-col gap-1.5">
          <div className="flex flex-wrap gap-2">
            {/* D'ufficio serve la motivazione: «Approva» apre il modulo invece di decidere subito. */}
            <button
              className="btn btn-primary touch-44"
              disabled={decide.isPending}
              onClick={() => (step.by_admin ? setMode("approved") : decide.mutate("approved"))}
            >
              {t(step.by_admin ? "separazione.byAdmin.approve" : "lavoro.elementsections.approve")}
            </button>
            {conditions && (
              <button className="btn touch-44" onClick={() => setMode("approved_with_conditions")}>
                {t("lavoro.elementsections.withConditions")}
              </button>
            )}
            <button className="btn touch-44" onClick={() => setMode("deferred")}>
              {t("lavoro.elementsections.defer")}
            </button>
            <button className="btn btn-danger touch-44" onClick={() => setMode("rejected")}>
              {t("lavoro.elementsections.reject")}
            </button>
          </div>
          {outcome && (
            <p className="m-0 max-w-2xl text-[12px] text-muted">
              {t(
                subject === "stage_gate"
                  ? "aperti.b.rinvia.approvazione"
                  : subject === "exception"
                    ? "aperti.b.rinvia.deroga"
                    : "aperti.b.rinvia.altro",
              )}
            </p>
          )}
        </div>
      ) : (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (withConds && !conds.some((c) => c.text.trim())) return;
            decide.mutate(mode);
          }}
        >
          {withConds ? (
            <>
              <CondizioniInput value={conds} onChange={setConds} />
              <label className="flex flex-col gap-1">
                <span className="label">{why ?? t("dafare.note.optional")}</span>
                <textarea
                  className="field min-h-12"
                  required={step.by_admin}
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                />
              </label>
            </>
          ) : (
            <label className="flex flex-col gap-1">
              <span className="label">{why ?? t("lavoro.elementsections.reason")}</span>
              <textarea className="field min-h-16" required value={text} onChange={(e) => setText(e.target.value)} />
            </label>
          )}
          <div className="flex gap-2">
            <button
              className={`btn touch-44 ${mode === "rejected" ? "btn-danger" : "btn-primary"}`}
              disabled={decide.isPending || (withConds && !conds.some((c) => c.text.trim()))}
            >
              {t("lavoro.elementsections.confirmDecision", { decision: decisionLabel(mode) })}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setMode(null)}>
              {t("lavoro.elementsections.cancel")}
            </button>
          </div>
        </form>
      )}
      <ErrorNote error={decide.error} />
    </div>
  );
}
