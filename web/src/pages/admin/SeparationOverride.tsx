// Blocco della separazione dei compiti su un'assegnazione: chi amministra può passare lo stesso, d'ufficio, con un
// motivo che resta nel registro. Chi non amministra vede solo il messaggio d'errore.
import { useState } from "react";
import { ApiError } from "../../http";
import { useT } from "../../i18n/react";

export function SeparationOverride({
  error,
  pending,
  onOverride,
}: {
  error: unknown;
  pending: boolean;
  onOverride: (reason: string) => void;
}) {
  const t = useT();
  const [reason, setReason] = useState("");
  const blocked = error instanceof ApiError && error.code === "validation.separation.blocked";
  if (!blocked || String(error.params?.can_override) !== "true") return null;
  return (
    <form
      className="flex flex-col gap-1.5 border-l-2 border-flag pl-3"
      data-testid="separazione-eccezione"
      onSubmit={(e) => {
        e.preventDefault();
        if (reason.trim()) onOverride(reason.trim());
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        {t("separation.blocked.override")}
        <textarea className="field min-h-16" value={reason} onChange={(e) => setReason(e.target.value)} />
      </label>
      <span className="text-xs text-muted">{t("separation.blocked.overrideHelp")}</span>
      <div>
        <button className="btn" type="submit" disabled={pending || !reason.trim()}>
          {t("separation.blocked.assignAnyway")}
        </button>
      </div>
    </form>
  );
}
