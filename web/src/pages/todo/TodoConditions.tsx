// «Da fare» → «Condizioni da soddisfare»: le condizioni poste da chi ha
// approvato, di cui chi guarda è responsabile, la più urgente prima. La voce apre la richiesta, dove la
// condizione si segna come soddisfatta (comitati/RequestConditions.tsx). Dati: /todo (internal/api/todo/todo_conditions.go).
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import type { ConditionTodo } from "../../api/committeesApi";
import { Card, Chip, Section } from "./TodoParts";

export const CONDITIONS_ID = "da-fare-condizioni";

export function TodoConditions({ items }: { items: ConditionTodo[] }) {
  const t = useT();
  return (
    <Section
      id={CONDITIONS_ID}
      title={t("committees.dafare.titolo")}
      count={items.length}
      hint={t("committees.dafare.aiuto")}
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
              {c.decided_by && <span>· {t("committees.dafare.postedBy", { name: c.decided_by })}</span>}
            </span>
          </div>
          {c.due && (
            <span className="flex flex-wrap gap-1.5">
              <Chip tone={c.late ? "danger" : ""}>
                {c.late
                  ? t("committees.conditions.scaduta", { date: fmtDate(c.due) })
                  : t("committees.conditions.within", { date: fmtDate(c.due) })}
              </Chip>
            </span>
          )}
          <Link to="/e/$key" params={{ key: c.element_key }} className="btn touch-44 self-start no-underline">
            {t("committees.dafare.open")}
          </Link>
        </Card>
      ))}
    </Section>
  );
}
