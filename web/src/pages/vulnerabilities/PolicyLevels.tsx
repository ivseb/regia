// Quanto essere severi: tre livelli pronti e le due regole che non stanno nella tabella dei giorni, i problemi già
// usati in attacchi e la conferma di una seconda persona.
import { Select } from "../../components/select";
import { SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Policy } from "../../api/vulnApi";
import { applyLevel, LEVELS, levelOf } from "../../lib/vulnLevels";

type Props = { p: Policy; set: (f: (p: Policy) => Policy) => void; ro: boolean };

export function PolicyLevels({ p, set, ro }: Props) {
  const t = useT();
  const level = levelOf(p);
  return (
    <section className="flex flex-col gap-3" aria-label={t("settings.vuln.level.title")} data-testid="vuln-levels">
      <SectionTitle>{t("settings.vuln.level.title")}</SectionTitle>
      <div role="group" aria-label={t("settings.vuln.level.title")} className="grid grid-cols-1 gap-3 md:grid-cols-3">
        {LEVELS.map((l) => (
          <button
            key={l}
            type="button"
            disabled={ro}
            aria-pressed={level === l}
            onClick={() => set((q) => applyLevel(q, l))}
            className={`flex cursor-pointer flex-col gap-1 border p-3 text-left text-fg ${level === l ? "border-accent bg-sel" : "border-hair bg-transparent hover:border-rule"}`}
          >
            <span className="font-semibold">{t(`settings.vuln.level.${l}`)}</span>
            <span className="text-[13px] text-muted">{t(`settings.vuln.level.${l}Text`)}</span>
          </button>
        ))}
      </div>
      <p className="m-0 text-[13px] text-muted" aria-live="polite">
        {t(level ? "settings.vuln.level.hint" : "settings.vuln.level.custom")}
      </p>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.vuln.exploited.label")}</span>
          <span className="flex items-center gap-2">
            <input
              className="field w-20 text-right font-mono"
              type="number"
              min={1}
              max={90}
              placeholder="–"
              disabled={ro}
              value={p.exploited_days ?? ""}
              onChange={(e) => {
                const n = Math.round(Number(e.target.value));
                set((q) => ({ ...q, exploited_days: n >= 1 ? Math.min(90, n) : null }));
              }}
            />
            {t("settings.vuln.daysLower")}
          </span>
          <span className="text-[12px] text-muted">{t("settings.vuln.exploited.hint")}</span>
        </label>
        <div className="flex flex-col gap-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("settings.vuln.secret.label")}</span>
            <span className="flex items-center gap-2">
              <input
                className="field w-20 text-right font-mono"
                type="number"
                min={1}
                max={90}
                placeholder="–"
                disabled={ro}
                value={p.secret_days ?? ""}
                onChange={(e) => {
                  const n = Math.round(Number(e.target.value));
                  set((q) => ({ ...q, secret_days: n >= 1 ? Math.min(90, n) : null }));
                }}
              />
              {t("settings.vuln.daysLower")}
            </span>
            <span className="text-[12px] text-muted">{t("settings.vuln.secret.hint")}</span>
          </label>
          <label className="flex items-start gap-2">
            <input
              type="checkbox"
              className="mt-1"
              disabled={ro}
              checked={!!p.valid_secret_waivers}
              onChange={(e) => set((q) => ({ ...q, valid_secret_waivers: e.target.checked }))}
            />
            <span>
              {t("settings.vuln.secret.waiver")}
              <span className="block text-[12px] text-muted">{t("settings.vuln.secret.waiverHint")}</span>
            </span>
          </label>
        </div>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.vuln.second.label")}</span>
          <Select
            className="field"
            disabled={ro}
            value={p.second_person}
            onChange={(e) => set((q) => ({ ...q, second_person: e.target.value as Policy["second_person"] }))}
          >
            <option value="off">{t("settings.vuln.second.off")}</option>
            <option value="critical">{t("settings.vuln.second.critical")}</option>
            <option value="high">{t("settings.vuln.second.high")}</option>
          </Select>
          <span className="text-[12px] text-muted">{t("settings.vuln.second.hint")}</span>
        </label>
      </div>
    </section>
  );
}
