// «Da fare» → «Condizioni da soddisfare» (verifica di usabilità, G12): le condizioni poste da chi ha
// approvato, di cui chi guarda è responsabile, la più urgente prima. La voce apre la richiesta, dove la
// condizione si segna come soddisfatta (comitati/CondizioniRichiesta.tsx). Dati: /todo (internal/api/dafare_condizioni.go).
import { Link } from "@tanstack/react-router";
import { useT } from "../i18n/react";
import { fmtDate } from "../i18n/format";
import type { ConditionTodo } from "../comitatiApi";
import { Card, Chip, Section } from "./DaFareParti";

export const CONDITIONS_ID = "da-fare-condizioni";

export function DaFareCondizioni({ items }: { items: ConditionTodo[] }) {
  const t = useT();
  return (
    <Section
      id={CONDITIONS_ID}
      title={t("comitati.dafare.titolo")}
      count={items.length}
      hint={t("comitati.dafare.aiuto")}
    >
      {items.map((c) => (
        <Card key={c.id} label={c.text}>
          <div className="flex flex-col gap-0.5" data-testid="dafare-condizione">
            <span className="text-[15px] font-semibold break-words">{c.text}</span>
            <span className="flex flex-wrap items-baseline gap-x-2 text-[12.5px] text-muted">
              <Link
                to="/e/$key"
                params={{ key: c.element_key }}
                className="font-mono font-medium text-accent no-underline hover:underline"
              >
                {c.element_key}
              </Link>
              <span>{c.title}</span>
              {c.decided_by && <span>· {t("comitati.dafare.postaDa", { name: c.decided_by })}</span>}
            </span>
          </div>
          {c.due && (
            <span className="flex flex-wrap gap-1.5">
              <Chip tone={c.late ? "danger" : ""}>
                {c.late
                  ? t("comitati.condizioni.scaduta", { date: fmtDate(c.due) })
                  : t("comitati.condizioni.entro", { date: fmtDate(c.due) })}
              </Chip>
            </span>
          )}
          <Link to="/e/$key" params={{ key: c.element_key }} className="btn touch-44 self-start no-underline">
            {t("comitati.dafare.apri")}
          </Link>
        </Card>
      ))}
    </Section>
  );
}
