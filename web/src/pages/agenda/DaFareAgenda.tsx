// «Da fare» → «Agenda degli organi» (ondata 5, C10): per chi presiede o verbalizza un organo prenotabile, le
// date da promettere dopo una seduta e gli esiti promessi da consegnare, con la scadenza in evidenza.
// Dati: /todo, campo agenda (internal/api/dafare_agenda.go). La voce apre la seduta, dove si promette e si consegna.
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import type { AgendaTodo } from "../../agendaApi";
import { Card, Chip, Section } from "../DaFareParti";
import { dayOf } from "./parti";

export const AGENDA_ID = "da-fare-agenda";

export function DaFareAgenda({ items }: { items: AgendaTodo[] }) {
  const t = useT();
  return (
    <Section id={AGENDA_ID} title={t("agenda.dafare.titolo")} count={items.length} hint={t("agenda.dafare.aiuto")}>
      {items.map((x) => (
        <Card key={x.id} label={`${x.key} ${x.title}`}>
          <div className="flex flex-col gap-0.5" data-testid="dafare-agenda">
            <span className="text-[15px] font-semibold break-words">
              {x.kind === "promise"
                ? t("agenda.dafare.prometti", { body: x.body })
                : t("agenda.dafare.consegna", { body: x.body })}
            </span>
            <span className="flex flex-wrap items-baseline gap-x-2 text-[12.5px] text-muted">
              <Link
                to="/e/$key"
                params={{ key: x.key }}
                className="font-mono font-medium text-accent no-underline hover:underline"
              >
                {x.key}
              </Link>
              <span>{x.title}</span>
            </span>
          </div>
          {x.due && (
            <span className="flex flex-wrap gap-1.5">
              <Chip tone={x.late ? "danger" : ""}>
                {x.late ? t("agenda.inRitardo", { date: dayOf(x.due) }) : t("agenda.entro", { date: dayOf(x.due) })}
              </Chip>
            </span>
          )}
          <Link
            to="/governance/sedute/$id"
            params={{ id: x.meeting_id }}
            className="btn touch-44 self-start no-underline"
          >
            {t("agenda.dafare.apri")}
          </Link>
        </Card>
      ))}
    </Section>
  );
}
