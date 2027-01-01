import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { type TodoWeek } from "../../api/todoApi";
import { useRefreshTodo } from "./TodoParts";
import { tempoApi, addDays, dayName, parseDay, totalText } from "../../api/tempoApi";

/** Decisione sul timesheet di un'altra persona, in linea: approva, oppure respingi con il motivo. */
export function DecideWeek({ week: w, onDone }: { week: TodoWeek; onDone: (msg: string) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState("");
  const [missing, setMissing] = useState(false);
  const member = w.member ?? "";
  const decide = useMutation({
    mutationFn: (approve: boolean) =>
      tempoApi.decide(w.member_id!, w.week, approve, approve ? undefined : reason.trim()),
    onSuccess: (_, approve) => {
      onDone(t(approve ? "todo.ts.approved" : "todo.ts.rejected", { member }));
      refresh();
    },
  });
  const submitReject = (e: FormEvent) => {
    e.preventDefault();
    if (!reason.trim()) return setMissing(true);
    decide.mutate(false);
  };
  const days = w.days ?? [];
  const id = `ts-${w.member_id}-${w.week}`;
  return (
    <>
      {days.some((m) => m > 0) && (
        <details className="text-[14px]">
          <summary className="touch-44 inline-flex cursor-pointer items-center text-accent">
            {t("todo.ts.detail")}
          </summary>
          <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0 tabular">
            {days.map((m, i) =>
              m > 0 ? (
                <li key={i}>
                  <span className="text-muted">{dayName(parseDay(addDays(w.week, i)))}</span> {totalText(m)}
                </li>
              ) : null,
            )}
          </ul>
        </details>
      )}
      {rejecting ? (
        <form onSubmit={submitReject} noValidate className="flex max-w-xl flex-col gap-2">
          <label htmlFor={`${id}-motivo`} className="text-[14px] font-semibold">
            {t("todo.ts.reason")}
          </label>
          <textarea
            id={`${id}-motivo`}
            autoFocus
            rows={3}
            className="field"
            aria-required="true"
            aria-invalid={missing || undefined}
            aria-describedby={`${id}-aiuto`}
            value={reason}
            onChange={(e) => {
              setReason(e.target.value);
              setMissing(false);
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                setRejecting(false);
                setMissing(false);
              }
            }}
          />
          <p id={`${id}-aiuto`} className={`m-0 text-[12.5px] ${missing ? "text-danger" : "text-muted"}`}>
            {missing ? t("todo.ts.reasonRequired") : t("todo.ts.reasonHint")}
          </p>
          <div className="flex flex-wrap gap-2">
            <button type="submit" className="btn btn-primary" disabled={decide.isPending}>
              {t("todo.ts.confirm")}
            </button>
            <button
              type="button"
              className="btn"
              onClick={() => {
                setRejecting(false);
                setMissing(false);
              }}
            >
              {t("todo.ts.cancel")}
            </button>
            {/* Mentre si scrive il motivo il timesheet resta a portata di mano. */}
            <Link to="/time" search={{ week: w.week, person: w.member_id }} className="btn btn-quiet no-underline">
              {t("todo.ts.open")}
            </Link>
          </div>
        </form>
      ) : (
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary" disabled={decide.isPending} onClick={() => decide.mutate(true)}>
            {t("todo.ts.approve")}
          </button>
          <button className="btn" onClick={() => setRejecting(true)}>
            {t("todo.ts.reject")}
          </button>
          <Link to="/time" search={{ week: w.week, person: w.member_id }} className="btn btn-quiet no-underline">
            {t("todo.ts.open")}
          </Link>
        </div>
      )}
      <ErrorNote error={decide.error} />
    </>
  );
}
