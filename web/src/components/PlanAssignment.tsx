import { useState } from "react";
import { ErrorNote } from "./ui";
import { tr as t } from "../i18n/core";
import { useScope, useScopeEdit } from "./useScope";
import { PlanSelect } from "./PlanSelect";

export function PlanAssignment({
  keys,
  from,
  done,
  remove = false,
}: {
  keys: string[];
  from?: string;
  done?: () => void;
  remove?: boolean;
}) {
  const [to, set] = useState("");
  const [reason, note] = useState("");
  const { plans, manage } = useScope();
  const m = useScopeEdit(() => {
    note("");
    set("");
    done?.();
  });
  const locked = plans.some((p) => p.frozen && (p.id === from || p.id === to));
  if (!keys.length || (locked && !manage)) return null;
  return (
    <div className="flex min-w-0 flex-wrap items-end gap-2 text-sm">
      <PlanSelect
        value={to}
        set={(v) => {
          set(v);
          m.reset();
        }}
        exclude={from}
      />
      {locked && (
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("releases.scope.why")}</span>
          <input className="field" maxLength={1000} value={reason} onChange={(e) => note(e.target.value)} />
        </label>
      )}
      <button
        type="button"
        className="btn btn-primary"
        disabled={!to || m.isPending || (locked && !reason.trim())}
        onClick={() =>
          m.mutate({
            action: from ? "move" : "assign",
            plan: to,
            keys,
            from,
            reason,
          })
        }
      >
        {t(from ? "releases.scope.move" : "releases.scope.assign")}
      </button>
      {remove && from && (
        <button
          type="button"
          className="btn"
          disabled={m.isPending || (locked && !reason.trim())}
          onClick={() => m.mutate({ action: "remove", plan: from, keys, reason })}
        >
          {t("releases.scope.remove")}
        </button>
      )}
      {m.isSuccess && <span role="status">{t("releases.scope.completed")}</span>}
      <ErrorNote error={m.error} />
    </div>
  );
}
