// La richiesta di firma di un ciclo di accettazione: il pulsante con chi firmerà, oppure che cosa manca e dove si sistema.
import { Link } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { testingApi, type AcceptanceView, type CycleView } from "../../api/testingApi";

/** Perché la firma non si può chiedere, detto con chi può rimediare. «signed» non si dice: l'esito è già scritto sopra. */
function Why({ a, onEdit }: { a: AcceptanceView; onEdit?: () => void }) {
  const t = useT();
  const app = a.missing?.application;
  const role = a.missing?.role ?? "";
  // Ciò che si sistema nel ciclo stesso ha qui il suo pulsante.
  const inCycle = a.why === "context" || (a.why === "signer" && !app);
  return (
    <div className="flex flex-col items-start gap-1 text-[12.5px] text-muted" data-testid="accettazione-manca">
      <span>
        {a.why === "signer"
          ? t(app ? "test.acc.why.signer" : "test.acc.why.signerNowhere", { role })
          : t(
              `test.acc.why.${a.why as "kind" | "requested" | "empty" | "results" | "permission" | "context" | "policy" | "self"}`,
            )}
      </span>
      {a.why === "signer" && app && (
        <Link to="/e/$key" params={{ key: app.key }} className="touch-44 text-accent underline">
          {t("test.acc.openApplication", { title: app.title })}
        </Link>
      )}
      {inCycle && onEdit && (
        <button type="button" className="touch-44 text-accent underline" onClick={onEdit}>
          {t("testing.context.edit")}
        </button>
      )}
    </div>
  );
}

export function AcceptanceRequest({
  d,
  a,
  onAsked,
  onEdit,
}: {
  d: CycleView;
  a: AcceptanceView;
  onAsked: () => void;
  /** Apre la finestra del ciclo, se chi guarda lo può cambiare. */
  onEdit?: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const request = useSingleSubmission({
    mutationFn: () => testingApi.requestAcceptance(d.id),
    onSuccess: (r) => {
      onAsked();
      qc.setQueryData(["testing", "cycle", d.id], r);
      void qc.invalidateQueries({ queryKey: ["testing", "cycles"] });
    },
  });
  if (!a.can_request) return a.why && a.why !== "signed" ? <Why a={a} onEdit={onEdit} /> : null;
  return (
    <>
      {a.signer && (
        <span className="text-[13px]" data-testid="accettazione-firmera">
          {t(`test.acc.signer.${a.signer.kind}`, { who: a.signer.names.join(", ") })}{" "}
          <Link to="/e/$key" params={{ key: a.signer.on.key }} className="text-accent underline">
            {a.signer.on.title}
          </Link>
          .
        </span>
      )}
      {(!d.application || !d.version) && (
        <span className="text-[12.5px] text-muted" data-testid="accettazione-gate">
          {t("test.acc.gateScope")}
        </span>
      )}
      <button
        type="button"
        className="btn btn-primary min-h-[44px] self-start"
        disabled={request.isPending}
        onClick={() => request.mutate()}
      >
        {t("test.acc.request")}
      </button>
      <ErrorNote error={request.error} />
    </>
  );
}
