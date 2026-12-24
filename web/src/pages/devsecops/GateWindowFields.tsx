// I parametri della finestra di rilascio: giorni, orari e periodi di blocco.
import { Select } from "../../components/select";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { loc } from "../../i18n/format";
import { asStr, asList } from "./gateParams";

/** Giorni della settimana abbreviati nella lingua corrente (lunedì = 1). */
const dayNames = () =>
  Array.from({ length: 7 }, (_, i) =>
    new Intl.DateTimeFormat(loc(), { weekday: "short" }).format(new Date(2024, 0, i + 1)),
  );

export function WindowFields({
  p,
  disabled,
  set,
}: {
  p: Record<string, unknown>;
  disabled: boolean;
  set: (patch: Record<string, unknown>) => void;
}) {
  const t = useT();
  const days = asList<number>(p.days);
  const black = asList<{ from: string; to: string; label?: string }>(p.blackouts);
  const setBlack = (i: number, patch: Partial<{ from: string; to: string; label: string }>) =>
    set({ blackouts: black.map((b, j) => (j === i ? { ...b, ...patch } : b)) });
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <fieldset className="m-0 flex min-w-0 flex-wrap items-center gap-1.5 border-0 p-0" disabled={disabled}>
        <legend className="mb-1 p-0 text-[12.5px] text-muted">{t("settings.gate.daysInWhichIt")}</legend>
        {dayNames().map((d, i) => {
          const on = days.includes(i + 1);
          return (
            <button
              key={d}
              type="button"
              aria-pressed={on}
              className={`border px-2 py-1 text-[12.5px] ${on ? "border-accent bg-sel font-semibold" : "border-hair"}`}
              onClick={() => set({ days: on ? days.filter((x) => x !== i + 1) : [...days, i + 1].sort() })}
            >
              {d}
            </button>
          );
        })}
      </fieldset>
      <div className="flex flex-wrap items-center gap-2 text-[13px]">
        {t("settings.gate.dalle")}
        <input
          type="time"
          className="field w-28 py-1 font-mono"
          aria-label={t("settings.gate.dalle2")}
          disabled={disabled}
          value={asStr(p.from, "08:00")}
          onChange={(e) => set({ from: e.target.value })}
        />
        {t("settings.gate.alle")}
        <input
          type="time"
          className="field w-28 py-1 font-mono"
          aria-label={t("settings.gate.alle2")}
          disabled={disabled}
          value={asStr(p.to, "18:00")}
          onChange={(e) => set({ to: e.target.value })}
        />
        <Select
          className="field w-auto py-1"
          aria-label={t("settings.gate.timeZone")}
          disabled={disabled}
          value={asStr(p.timezone, "Europe/Rome")}
          onChange={(e) => set({ timezone: e.target.value })}
        >
          {["Europe/Rome", "Europe/London", "Europe/Berlin", "UTC", "America/New_York"].map((z) => (
            <option key={z}>{z}</option>
          ))}
        </Select>
      </div>
      <div className="flex flex-col gap-2">
        <span className="text-[12.5px] text-muted">{t("settings.gate.calendarBlocksClosures")}</span>
        {black.map((b, i) => (
          <div key={i} className="flex flex-wrap items-center gap-2 text-[13px]">
            {t("settings.gate.dal")}
            <input
              type="date"
              className="field w-auto py-1 font-mono"
              aria-label={t("settings.common.dal")}
              disabled={disabled}
              value={b.from}
              onChange={(e) => setBlack(i, { from: e.target.value })}
            />
            {t("settings.gate.al")}
            <input
              type="date"
              className="field w-auto py-1 font-mono"
              aria-label={t("settings.gate.toCap")}
              disabled={disabled}
              value={b.to}
              onChange={(e) => setBlack(i, { to: e.target.value })}
            />
            <input
              className="field min-w-0 flex-1 basis-40 py-1"
              aria-label={t("settings.gate.blockReason")}
              placeholder={t("settings.gate.motivo")}
              disabled={disabled}
              value={b.label ?? ""}
              onChange={(e) => setBlack(i, { label: e.target.value })}
            />
            {!disabled && (
              <button
                type="button"
                className="text-[12px] text-muted underline"
                onClick={() => set({ blackouts: black.filter((_, j) => j !== i) })}
              >
                {t("settings.common.drop2")}
              </button>
            )}
          </div>
        ))}
        {!disabled && (
          <button
            type="button"
            className="btn self-start py-1 text-[12.5px]"
            onClick={() => set({ blackouts: [...black, { from: "", to: "", label: "" }] })}
          >
            {t("settings.gate.addABlock")}
          </button>
        )}
        <span className="text-[12px] text-muted">
          {t("gate.window.sharedBlackouts")}{" "}
          <Link to="/change/calendar" className="text-accent underline">
            {t("gate.window.openCalendar")}
          </Link>
        </span>
      </div>
      <fieldset className="m-0 flex min-w-0 flex-col gap-1.5 border-0 p-0" disabled={disabled}>
        <legend className="mb-1 p-0 text-[12.5px] text-muted">{t("gate.window.changeLegend")}</legend>
        <label className="flex items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            checked={p.use_change_window === true}
            onChange={(e) => set({ use_change_window: e.target.checked || undefined })}
          />
          {t("gate.window.useChangeWindow")}
        </label>
        <label className="flex items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            checked={p.emergency_ignores_window === true}
            onChange={(e) => set({ emergency_ignores_window: e.target.checked || undefined })}
          />
          {t("gate.window.emergencyWindow")}
        </label>
        <label className="flex items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            checked={p.emergency_ignores_blackout === true}
            onChange={(e) => set({ emergency_ignores_blackout: e.target.checked || undefined })}
          />
          {t("gate.window.emergencyBlackout")}
        </label>
        <span className="text-[12px] text-muted">{t("gate.window.changeHelp")}</span>
      </fieldset>
    </div>
  );
}

// ---------------------------------------------------------------------
// Anteprima: cosa succederebbe ora
