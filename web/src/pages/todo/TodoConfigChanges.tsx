import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { Card, CardRow, Section, SECTION_ID } from "./TodoParts";
import { proposalTitle } from "../../api/fourEyesApi";
import type { Proposal } from "../../lib/fourEyesModel";

// Modifiche alla configurazione che aspettano la mia approvazione (quattro occhi): «Cosa cambia» sta nella
// pagina della proposta; qui basta riconoscerle e aprirle.
export function ConfigChanges({ items }: { items: Proposal[] }) {
  const t = useT();
  return (
    <Section
      id={SECTION_ID.config}
      title={t("settings.quattroOcchi.todo.title")}
      count={items.length}
      hint={t("settings.quattroOcchi.todo.hint")}
    >
      {items.map((p) => (
        <Card key={p.id}>
          <CardRow
            main={
              <div className="flex flex-col gap-0.5" data-testid="dafare-modifica">
                <span className="text-[15px] font-semibold">{proposalTitle(p)}</span>
                <span className="text-[12.5px] text-muted">
                  {t("settings.quattroOcchi.row.by", { name: p.proposed_by ?? "—" })} · {fmtDateTime(p.proposed_at)}
                </span>
              </div>
            }
            actions={
              <Link to="/settings/proposals/$id" params={{ id: p.id }} className="btn touch-44 self-start no-underline">
                {t("settings.quattroOcchi.todo.open")}
              </Link>
            }
          />
        </Card>
      ))}
    </Section>
  );
}
