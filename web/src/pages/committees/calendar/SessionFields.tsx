// I campi di una seduta, uguali quando la si crea e quando la si modifica: giorno, dalle–alle, luogo, collegamento,
// titolo e posti da prenotare. Spostare l'inizio porta con sé la fine: la durata resta quella.
import type { GovBody } from "../../../api";
import { useT } from "../../../i18n/react";
import { DEFAULT_MINUTES, hhmm, minutesBetween, minutesOf } from "./calendarModel";

export type SessionDraft = {
  day: string;
  from: string;
  to: string;
  title: string;
  location: string;
  link: string;
  bookable: boolean;
  seats: string;
};

/** I posti proposti: quante iniziative stanno nella durata, al ritmo dell'organo. */
export const seatsFor = (body: GovBody | undefined, minutes: number | null) =>
  String(Math.max(1, Math.min(50, Math.floor((minutes ?? DEFAULT_MINUTES) / (body?.slot_minutes || 30)))));

export function SessionFields({
  draft,
  onChange,
  body,
}: {
  draft: SessionDraft;
  onChange: (d: SessionDraft) => void;
  body?: GovBody;
}) {
  const t = useT();
  const set = (p: Partial<SessionDraft>) => onChange({ ...draft, ...p });
  const minutes = minutesBetween(draft.from, draft.to);
  return (
    <>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-[1.4fr_1fr_1fr]">
        <label className="col-span-2 flex flex-col gap-1 sm:col-span-1">
          <span className="label">{t("bodies.cal.day")}</span>
          <input
            className="field"
            type="date"
            required
            value={draft.day}
            onChange={(e) => set({ day: e.target.value })}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("bodies.cal.from")}</span>
          <input
            className="field"
            type="time"
            required
            value={draft.from}
            onChange={(e) =>
              set({
                from: e.target.value,
                to: e.target.value && minutes ? hhmm(minutesOf(e.target.value) + minutes) : draft.to,
              })
            }
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("bodies.cal.to")}</span>
          <input
            className="field"
            type="time"
            required
            value={draft.to}
            aria-invalid={minutes === null || undefined}
            onChange={(e) => set({ to: e.target.value })}
          />
        </label>
      </div>
      {minutes === null && draft.from && draft.to && (
        <p className="m-0 text-[12.5px] text-danger" role="alert">
          {t("bodies.cal.durationWrong")}
        </p>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("work.governance.form.location")}</span>
        <input
          className="field"
          maxLength={200}
          value={draft.location}
          onChange={(e) => set({ location: e.target.value })}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("work.governance.form.link")}</span>
        <input
          className="field"
          type="url"
          placeholder="https://"
          value={draft.link}
          onChange={(e) => set({ link: e.target.value })}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("work.governance.form.title")}</span>
        <input
          className="field"
          maxLength={200}
          placeholder={body ? t("work.governance.form.titlePh", { name: body.name }) : ""}
          value={draft.title}
          onChange={(e) => set({ title: e.target.value })}
        />
      </label>
      {body?.bookable && (
        <div className="flex flex-wrap items-end gap-x-5 gap-y-2">
          <label className="touch-44 flex items-center gap-2">
            <input type="checkbox" checked={draft.bookable} onChange={(e) => set({ bookable: e.target.checked })} />
            {t("bodies.cal.bookable")}
          </label>
          {draft.bookable && (
            <label className="flex items-center gap-2">
              <span className="text-[12.5px] text-muted">{t("bodies.cal.seats")}</span>
              <input
                className="field w-20 font-mono"
                type="number"
                min={1}
                max={50}
                required
                value={draft.seats}
                onChange={(e) => set({ seats: e.target.value })}
              />
            </label>
          )}
        </div>
      )}
    </>
  );
}
