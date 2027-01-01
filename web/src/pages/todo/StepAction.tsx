// Il passaggio di fase che spetta a chi guarda: pulsante, controlli che lo fermano e domanda con «Che cosa succede».
import { useState, type FormEvent, type ReactNode } from "react";
import { useMutation } from "@tanstack/react-query";
import { api } from "../../api";
import { todoApi, type TodoItem } from "../../api/todoApi";
import { RemedyButton } from "../../components/Remedy";
import { StepEffects } from "../../components/StepEffects";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import { needsConfirm } from "../../lib/transitions";
import { useRefreshTodo, type DoneMsg } from "./TodoParts";

/**
 * Il passaggio di fase dalla voce. Come nella scheda (Transitions.tsx): i passaggi importanti («Avvia
 * l'esecuzione», chiusure, annullamenti) e quelli con un controllo che avvisa (budget non approvato,
 * condizioni aperte) chiedono conferma con gli stessi avvisi; con il commento obbligatorio si apre il
 * campo. Bloccato, dice perché e porta dove si rimedia.
 */
export function StepAction({
  it,
  onDone,
  secondary,
  primaryLink,
  quiet = false,
}: {
  it: TodoItem;
  onDone: (msg: DoneMsg) => void;
  secondary?: ReactNode;
  primaryLink?: ReactNode;
  /** Non è la strada principale (torna indietro, sospende): il pulsante resta discreto. */
  quiet?: boolean;
}) {
  const t = useT();
  const stateName = useStateName();
  const refresh = useRefreshTodo();
  const [asking, setAsking] = useState(false);
  const [text, setText] = useState("");
  const step = it.step;
  const run = useMutation({
    mutationFn: async () => {
      await api.transition(it.id, step!.to, text.trim() || undefined);
      // Accettato il work package agile nasce l'epic sulla board del team: la conferma porta lì.
      if (it.kind !== "wp") return null;
      return (await todoApi.bornEpics(it.id).catch(() => null))?.items[0] ?? null;
    },
    onSuccess: (epic) => {
      setAsking(false);
      setText("");
      // Ogni conferma porta dove si continua: l'epic appena nato, altrimenti la voce stessa.
      if (epic)
        onDone({
          text: t("todo.tasks.done.epic", { key: epic.key, board: epic.board }),
          link: { label: t("todo.tasks.done.addStories"), to: "/e/$key", params: { key: epic.key } },
        });
      else if (it.key)
        onDone({
          text: t("todo.s.done", { key: it.key }),
          link: { label: t("todo.tasks.done.open", { key: it.key }), to: "/e/$key", params: { key: it.key } },
        });
      else onDone(t("todo.s.done", { key: it.title }));
      refresh();
    },
  });
  if (!step) return <>{primaryLink ?? secondary}</>;
  const key = it.key ?? it.title;
  const blocked = step.blocked?.[0];
  const failed = (step.gates ?? []).filter((g) => !g.passed && g.message);
  const confirm = needsConfirm(step);
  const ready = !step.comment_required || text.trim().length > 0;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ready && !run.isPending) run.mutate();
  };
  const formId = `conferma-${it.id}`;
  return (
    <div className="flex flex-col gap-2">
      <div role="group" aria-label={t("todo.s.group", { key })} className="flex flex-wrap items-center gap-2">
        {primaryLink}
        <button
          type="button"
          className={`btn touch-44 ${primaryLink || quiet ? "" : "btn-primary"}`}
          disabled={!!blocked || run.isPending}
          title={blocked}
          aria-describedby={blocked ? `blocco-${it.id}` : undefined}
          aria-haspopup={confirm ? "dialog" : undefined}
          aria-expanded={confirm || step.comment_required ? asking : undefined}
          onClick={() => (confirm || step.comment_required ? setAsking(!asking) : run.mutate())}
        >
          {step.label || step.to}
        </button>
        {secondary}
      </div>
      {/* Ferma: ogni controllo non superato con il suo rimedio (chi non può scrivere il budget lo chiede). */}
      {blocked && (
        <ul
          id={`blocco-${it.id}`}
          className="m-0 flex list-none flex-col gap-1 p-0 text-[12.5px] text-muted"
          data-testid="dafare-blocco"
        >
          {it.estimate_waits && (
            <li className="text-fg">{t("todo.tasks.estimate.first", { who: it.estimate_waits })}</li>
          )}
          {failed.length === 0 ? (
            <li>{step.blocked.join("; ")}</li>
          ) : (
            failed.map((g, i) => (
              <li key={g.key + i} className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                <span>{g.message}</span>
                {it.key && <RemedyButton remedy={g.remedy} gateKey={g.key} elementKey={it.key} />}
              </li>
            ))
          )}
        </ul>
      )}
      {asking && (
        <form
          onSubmit={submit}
          role={confirm ? "alertdialog" : undefined}
          aria-labelledby={confirm ? formId : undefined}
          className={`flex flex-col gap-2 ${confirm ? "border-l-[3px] border-flag pl-3" : ""}`}
          data-testid={confirm ? "conferma-passaggio" : "motivazione-passaggio"}
        >
          {confirm && (
            <>
              <p id={formId} className="m-0 font-semibold">
                {t("budgetCheck.confirmTitle", { step: step.label })}
              </p>
              <StepEffects
                step={step}
                itemKey={key}
                phase={stateName(step.to)}
                remedy={(g) => it.key && <RemedyButton remedy={g.remedy} gateKey={g.key} elementKey={it.key} />}
              />
            </>
          )}
          {step.comment_required && (
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label text-muted">{t("todo.s.comment")}</span>
              <input
                autoFocus
                className="field"
                value={text}
                maxLength={2000}
                required
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => e.key === "Escape" && setAsking(false)}
              />
            </label>
          )}
          <div className="flex flex-wrap gap-2">
            <button
              className="btn btn-primary touch-44"
              autoFocus={!step.comment_required}
              disabled={!ready || run.isPending}
            >
              {step.confirm
                ? t("transitions.go", { label: step.label })
                : confirm
                  ? t("budgetCheck.confirmGo")
                  : t("todo.s.send")}
            </button>
            <button type="button" className="btn btn-quiet touch-44" onClick={() => setAsking(false)}>
              {t("todo.s.cancel")}
            </button>
          </div>
        </form>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}
