// Punto all'ordine del giorno senza un passo d'approvazione dell'organo (verifica per compiti,
//): la decisione della seduta resta agli atti e non sposta la richiesta. Il segretario lo
// legge prima del clic, con l'approvazione che serve davvero e chi la decide
// (internal/modules/governance/open_steps.go), e dopo la decisione si ricorda dove è rimasta.
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import type { AgendaItemMore } from "../../committeesApi";

export function DoesNotMoveRequest({ it, after }: { it: AgendaItemMore; after?: boolean }) {
  const t = useT();
  if (it.step_active) return null;
  const o = it.open_approval;
  const next = o
    ? o.approvers.length > 0
      ? t("committees.meetingActions.serve", { stage: o.stage, who: o.approvers.join(", ") })
      : t("committees.meetingActions.serveSenzaNomi", { stage: o.stage })
    : t("committees.meetingActions.nessunaAperta");
  return (
    <p
      className="m-0 flex flex-col gap-0.5 border-l-2 border-flag pl-2 text-[12.5px]"
      data-testid="decisione-non-sposta"
    >
      <span className="font-semibold">
        {after ? t("committees.meetingActions.dopo", { state: it.state }) : t("committees.meetingActions.nonSposta")}
      </span>
      <span>
        {next}{" "}
        <Link
          to="/e/$key"
          params={{ key: it.key }}
          search={{ scheda: "approvazioni" }}
          className="text-accent underline"
        >
          {t("committees.meetingActions.apriRichiesta", { key: it.key })}
        </Link>
      </span>
    </p>
  );
}
