// L'errore di un invio in approvazione. Se manca chi ha un ruolo («manca «Sponsor»: assegnalo in Persone e ruoli»)
// c'è anche il pulsante che apre l'elemento con quel ruolo pronto da assegnare: il messaggio da solo non dice dove andare.
import { useNavigate } from "@tanstack/react-router";
import { ApiError } from "../../api";
import { useT } from "../../i18n/react";
import { ErrorNote } from "../../components/ui";
import { announceRemedy } from "../../components/Remedy";

export function SubmitError({ error, elementKey }: { error: unknown; elementKey: string }) {
  const t = useT();
  const navigate = useNavigate();
  if (!error) return null;
  const p = error instanceof ApiError && error.code === "validation.approval.role_missing" ? error.params : undefined;
  return (
    <div className="flex flex-col items-start gap-2">
      <ErrorNote error={error} />
      {p?.role_key && (
        <button
          type="button"
          className="btn touch-44"
          data-testid="assegna-ruolo"
          onClick={() => {
            announceRemedy({ kind: "roles", target: String(p.role_key) });
            void navigate({ to: "/e/$key", params: { key: elementKey } });
          }}
        >
          {t("remedy.roles", { role: String(p.role) })}
        </button>
      )}
    </div>
  );
}
