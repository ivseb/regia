// «Prenotabile» nel modulo dell'organo (pages/committees/Governance.tsx, BodyForm): l'organo pubblica finestre che chi
// porta un'iniziativa prenota; durata dello spazio di un'iniziativa e giorni proposti per l'esito.
import type { GovBody } from "../../api";
import { useT } from "../../i18n/react";

export type AgendaFields = { bookable: boolean; slotMinutes: string; outcomeDays: string };

export const agendaFieldsOf = (body?: GovBody): AgendaFields => ({
  bookable: body?.bookable ?? false,
  slotMinutes: String(body?.slot_minutes ?? 30),
  outcomeDays: String(body?.outcome_days ?? 10),
});

/** Quel che il modulo manda al server. */
export const agendaFieldsInput = (c: AgendaFields) => ({
  bookable: c.bookable,
  slot_minutes: Number(c.slotMinutes) || 30,
  outcome_days: Number(c.outcomeDays) || 10,
});

export function BookableFields({ value, onChange }: { value: AgendaFields; onChange: (v: AgendaFields) => void }) {
  const t = useT();
  return (
    <>
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-1"
          checked={value.bookable}
          onChange={(e) => onChange({ ...value, bookable: e.target.checked })}
          data-testid="organo-prenotabile"
        />
        <span className="flex flex-col">
          <span>{t("agenda.organo.bookable")}</span>
          <span className="text-[12.5px] text-muted">{t("agenda.organo.bookableHelp")}</span>
        </span>
      </label>
      {value.bookable && (
        <div className="flex flex-wrap gap-x-6 gap-y-3">
          <label className="flex flex-col gap-1">
            <span className="label">{t("agenda.organo.minuti")}</span>
            <input
              type="number"
              min={5}
              max={240}
              className="field w-24 font-mono"
              value={value.slotMinutes}
              onChange={(e) => onChange({ ...value, slotMinutes: e.target.value })}
            />
          </label>
          <label className="flex max-w-xs flex-col gap-1">
            <span className="label">{t("agenda.organo.giorni")}</span>
            <input
              type="number"
              min={1}
              max={120}
              className="field w-24 font-mono"
              value={value.outcomeDays}
              onChange={(e) => onChange({ ...value, outcomeDays: e.target.value })}
            />
            <span className="text-[12.5px] text-muted">{t("agenda.organo.daysHelp")}</span>
          </label>
        </div>
      )}
    </>
  );
}
