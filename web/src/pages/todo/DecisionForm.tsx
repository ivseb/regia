import { useEffect, useRef, useState, type FormEvent } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { todoApi, type Decision, type Todo, type TodoDecision } from "../../api/todoApi";
import { useRefreshTodo, type DoneMsg } from "./TodoParts";
import { ConditionsInput, emptyCondition } from "../committees/ConditionsInput";
import type { ConditionInput } from "../../api/committeesApi";

const DECISIONS: {
  key: Decision;
  label: "todo.decision.approved" | "todo.decision.conditions" | "todo.decision.deferred" | "todo.decision.rejected";
  quiet?: boolean;
}[] = [
  { key: "approved", label: "todo.decision.approved" },
  { key: "approved_with_conditions", label: "todo.decision.conditions" },
  { key: "deferred", label: "todo.decision.deferred", quiet: true },
  { key: "rejected", label: "todo.decision.rejected", quiet: true },
];

export function DecisionForm({ d, onDone }: { d: TodoDecision; onDone: (m: DoneMsg) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const qc = useQueryClient();
  const [choice, setChoice] = useState<Decision | null>(null);
  const [text, setText] = useState("");
  // Le condizioni una per una, con chi le soddisfa e la scadenza (come in seduta).
  const [conds, setConds] = useState<ConditionInput[]>([emptyCondition()]);
  const input = useRef<HTMLInputElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const withConds = choice === "approved_with_conditions";
  const decide = useMutation({
    mutationFn: ({ decision, note }: { decision: Decision; note: string }) =>
      todoApi.decide(d.step_id, decision, note, decision === "approved_with_conditions" ? conds : undefined),
    onSuccess: (_r, v) => {
      onDone({
        text: t("todo.decision.done", {
          key: d.element_key || d.title,
          decision: t(`todo.decision.result.${v.decision}` as const),
        }),
        link: d.element_key
          ? {
              label: t("todo.tasks.done.open", { key: d.element_key }),
              to: "/e/$key",
              params: { key: d.element_key },
            }
          : undefined,
      });
      setChoice(null);
      setText("");
      setConds([emptyCondition()]);
      // La carta decisa esce subito: l'elenco intero si ricalcola dopo, e sotto carico ci mette secondi.
      qc.setQueryData<Todo>(["todo"], (old) =>
        old ? { ...old, decisions: old.decisions.filter((x) => x.step_id !== d.step_id) } : old,
      );
      refresh();
    },
  });
  useEffect(() => {
    if (choice === "approved_with_conditions")
      form.current?.querySelector<HTMLInputElement>("[data-testid=condizioni-input] input")?.focus();
    else if (choice) input.current?.focus();
  }, [choice]);
  // D'ufficio la motivazione serve sempre: si scrive qui, senza un secondo riquadro dopo «Invia».
  const needsText = choice !== null && (!!d.by_admin || (choice !== "approved" && !withConds));
  const condsOk = conds.some((c) => c.text.trim());
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!choice || decide.isPending) return;
    if (needsText && !text.trim()) return;
    if (withConds && !condsOk) return;
    decide.mutate({ decision: choice, note: text.trim() });
  };
  const noteLabel = d.by_admin
    ? t("separation.byAdmin.why")
    : choice === "approved" || withConds
      ? t("todo.note.optional")
      : t("todo.note.reason");
  return (
    <>
      <div
        role="group"
        aria-label={t("todo.decision.group", { key: d.element_key || d.title })}
        className="flex flex-wrap gap-2"
      >
        {DECISIONS.filter((x) => d.element_key || x.key !== "approved_with_conditions").map((x) => (
          <button
            key={x.key}
            type="button"
            aria-pressed={choice === x.key}
            className={`btn ${x.quiet ? "btn-quiet" : ""} ${choice === x.key ? "btn-primary" : ""}`}
            onClick={() => setChoice(choice === x.key ? null : x.key)}
          >
            {t(d.by_admin && x.key === "approved" ? "separation.byAdmin.approve" : x.label)}
          </button>
        ))}
      </div>
      {choice && (
        <form ref={form} onSubmit={submit} className="flex flex-wrap items-center gap-2">
          {withConds && (
            <div className="min-w-0 basis-full">
              <ConditionsInput value={conds} onChange={setConds} />
            </div>
          )}
          <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
            <span className="label text-muted">{noteLabel}</span>
            <input
              ref={input}
              className="field"
              value={text}
              maxLength={2000}
              required={needsText}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Escape") setChoice(null);
              }}
            />
          </label>
          <span className="flex items-end gap-2 self-end">
            <button
              className="btn btn-primary"
              disabled={decide.isPending || (needsText && !text.trim()) || (withConds && !condsOk)}
            >
              {decide.isPending ? t("todo.decision.sending") : t("todo.decision.send")}
            </button>
            <button type="button" className="btn btn-quiet" onClick={() => setChoice(null)}>
              {t("todo.cancel")}
            </button>
          </span>
          <OutcomeNote d={d} choice={choice} />
        </form>
      )}
      <ErrorNote error={decide.error} />
    </>
  );
}

/** Cosa succede con l'esito scelto, come la configurazione dell'iter l'ha stabilito (la fase d'arrivo e chi la segue). */
function OutcomeNote({ d, choice }: { d: TodoDecision; choice: Decision }) {
  const t = useT();
  const to = choice === "rejected" ? d.to_reject : choice === "deferred" ? d.to_defer : d.to_approve;
  if (d.approval_subject !== "stage_gate") {
    // Fuori dallo stage-gate «Rinvia» non dice da solo cosa succede: lo si scrive.
    // Un'eccezione respinta non «chiude» nulla: le vulnerabilità tornano da correggere.
    if (d.approval_subject === "vuln_exception") {
      return choice === "rejected" || choice === "deferred" ? (
        <p className="m-0 basis-full text-[12.5px] text-muted" data-testid="decisione-esito">
          {t(choice === "rejected" ? "todo.exc.rejectExplain" : "todo.exc.deferExplain")}
        </p>
      ) : null;
    }
    return choice === "deferred" ? (
      <p className="m-0 basis-full text-[12.5px] text-muted" data-testid="decisione-esito">
        {t(d.approval_subject === "exception" ? "todo.postpone.deroga" : "todo.postpone.altro")}
      </p>
    ) : null;
  }
  const text = to
    ? choice === "rejected"
      ? t("todo.hints.esito.reject", { phase: to })
      : choice === "deferred"
        ? t("todo.hints.esito.defer", { phase: to })
        : choice === "approved_with_conditions"
          ? t("todo.hints.esito.conditions", { phase: to })
          : t("todo.hints.esito.approve", { phase: to })
    : choice === "rejected"
      ? t("todo.hints.esito.rejectStay")
      : choice === "deferred"
        ? t("todo.hints.esito.deferStay")
        : t("todo.hints.esito.approveStay");
  return (
    <p className="m-0 basis-full text-[12.5px] text-muted" data-testid="decisione-esito">
      {text}
    </p>
  );
}
