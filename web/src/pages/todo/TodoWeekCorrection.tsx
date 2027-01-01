import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { type TodoWeek } from "../../api/todoApi";
import { useRefreshTodo } from "./TodoParts";
import { tempoApi } from "../../api/tempoApi";

/**
 * Correzione chiesta su una settimana approvata (come in /time): «Riapri la settimana», con un motivo
 * facoltativo, oppure «Lascia chiusa» con il motivo. Non è una settimana da approvare.
 */
export function CorrectWeek({ week: w, onDone }: { week: TodoWeek; onDone: (msg: string) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const qc = useQueryClient();
  const [mode, setMode] = useState<"reopen" | "keep" | null>(null);
  const [reason, setReason] = useState("");
  const member = w.member ?? "";
  const act = useMutation({
    mutationFn: async (m: "reopen" | "keep") => {
      if (m === "reopen") await tempoApi.reopen(w.member_id!, w.week, reason.trim());
      else await tempoApi.declineCorrection(w.member_id!, w.week, reason.trim());
    },
    onSuccess: (_r, m) => {
      onDone(t(m === "reopen" ? "todo.time.reopened" : "todo.time.keptClosed", { member }));
      setMode(null);
      setReason("");
      qc.invalidateQueries({ queryKey: ["tempo"] });
      refresh();
    },
  });
  const id = `corr-${w.member_id}-${w.week}`;
  const ok = mode === "reopen" || reason.trim().length > 0;
  return (
    <>
      {mode ? (
        <form
          className="flex max-w-xl flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (ok && !act.isPending) act.mutate(mode);
          }}
        >
          <label htmlFor={`${id}-motivo`} className="text-[14px] font-semibold">
            {t(mode === "reopen" ? "todo.time.reopenReason" : "todo.time.keepReason")}
          </label>
          <textarea
            id={`${id}-motivo`}
            autoFocus
            rows={2}
            className="field"
            required={mode === "keep"}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            onKeyDown={(e) => e.key === "Escape" && setMode(null)}
          />
          <div className="flex flex-wrap gap-2">
            <button type="submit" className="btn btn-primary" disabled={!ok || act.isPending}>
              {t(mode === "reopen" ? "todo.time.reopen" : "todo.time.keepClosed")}
            </button>
            <button type="button" className="btn" onClick={() => setMode(null)}>
              {t("todo.ts.cancel")}
            </button>
          </div>
        </form>
      ) : (
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary" onClick={() => setMode("reopen")}>
            {t("todo.time.reopen")}
          </button>
          <button className="btn" onClick={() => setMode("keep")}>
            {t("todo.time.keepClosed")}
          </button>
          <Link to="/time" search={{ week: w.week, person: w.member_id }} className="btn btn-quiet no-underline">
            {t("todo.ts.open")}
          </Link>
        </div>
      )}
      <ErrorNote error={act.error} />
    </>
  );
}
