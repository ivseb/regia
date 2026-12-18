// «Pianifica un rilascio» (R1): il pulsante c'è sempre. A chi non ha il ruolo «Release manager» resta
// disattivato e dice chi lo concede, come promette la guida; chi lo ha apre il modulo (con `day`, già
// con la data scelta nel calendario).
import { Link } from "@tanstack/react-router";
import { grantorsText, useGrantors } from "../../chiConcede";
import { tr } from "../../i18n/core";

export function BottonePianifica({
  canPlan,
  onClick,
  day,
  grantors,
}: {
  canPlan: boolean;
  onClick?: () => void;
  day?: string;
  grantors?: string[];
}) {
  const g = useGrantors(!canPlan && grantors === undefined);
  if (canPlan) {
    return onClick ? (
      <button type="button" className="btn btn-primary" onClick={onClick} data-testid="apri-pianifica">
        {tr("ondata.rilasci.pianifica")}
      </button>
    ) : (
      <Link
        to="/rilasci"
        search={{ pianifica: true, giorno: day }}
        className="btn btn-primary no-underline"
        data-testid="apri-pianifica"
      >
        {tr("ondata.rilasci.pianifica")}
      </Link>
    );
  }
  const motivo = tr("pannelli.ril.pianifica.disattivo", { nomi: grantorsText(grantors ?? g.data?.names) });
  return (
    <span className="flex flex-col items-start gap-1">
      <button
        type="button"
        className="btn"
        disabled
        aria-describedby="pianifica-motivo"
        data-testid="apri-pianifica-disattivo"
      >
        {tr("ondata.rilasci.pianifica")}
      </button>
      <span id="pianifica-motivo" className="max-w-[34ch] text-[12.5px] text-muted" data-testid="pianifica-motivo">
        {motivo}
      </span>
    </span>
  );
}
