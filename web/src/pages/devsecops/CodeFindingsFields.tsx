// I parametri della regola «Rilievi del codice»: che cosa si cerca, da quale gravità ferma, e se l'analisi è obbligatoria.
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { CODE_CATEGORIES, type CodeFindingsParams } from "../../api/gateApi";

export function CodeFindingsFields({
  p,
  disabled,
  onChange,
}: {
  p: CodeFindingsParams;
  disabled: boolean;
  onChange: (p: CodeFindingsParams) => void;
}) {
  const t = useT();
  const toggle = (c: (typeof CODE_CATEGORIES)[number]) =>
    onChange({
      ...p,
      categories: CODE_CATEGORIES.filter((x) => (x === c ? !p.categories.includes(x) : p.categories.includes(x))),
    });
  return (
    <>
      <fieldset className="m-0 flex min-w-0 flex-col gap-1.5 border-0 p-0">
        <legend className="label p-0">{t("settings.gate.code.what")}</legend>
        {CODE_CATEGORIES.map((c) => (
          <label key={c} className="flex items-center gap-2 text-[13px]">
            <input
              type="checkbox"
              disabled={disabled || (p.categories.length === 1 && p.categories[0] === c)}
              checked={p.categories.includes(c)}
              onChange={() => toggle(c)}
            />
            {t(`settings.gate.code.${c}`)}
          </label>
        ))}
      </fieldset>
      {p.categories.includes("secret") && (
        <label className="flex items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            disabled={disabled}
            checked={p.valid_only}
            onChange={(e) => onChange({ ...p, valid_only: e.target.checked })}
          />
          {t("settings.gate.code.validOnly")}
        </label>
      )}
      <label className="flex flex-wrap items-center gap-2 text-[13px]">
        {t("settings.gate.code.from")}
        <Select
          className="field w-auto py-1"
          disabled={disabled}
          value={p.severity}
          onChange={(e) => onChange({ ...p, severity: e.target.value as CodeFindingsParams["severity"] })}
        >
          <option value="critical">{t("settings.gate.code.sevCritical")}</option>
          <option value="high">{t("settings.gate.code.sevHigh")}</option>
          <option value="medium">{t("settings.gate.code.sevMedium")}</option>
        </Select>
        {t("settings.common.beyond")}
        <input
          className="field w-16 py-1 font-mono"
          inputMode="numeric"
          disabled={disabled}
          aria-label={t("settings.gate.howManyAreTolerated")}
          value={p.max}
          onChange={(e) => onChange({ ...p, max: Number(e.target.value.replace(/\D/g, "")) || 0 })}
        />
      </label>
      <label className="flex items-center gap-2 text-[13px]">
        <input
          type="checkbox"
          disabled={disabled}
          checked={p.require_scan}
          onChange={(e) => onChange({ ...p, require_scan: e.target.checked })}
        />
        {t("settings.gate.code.scan")}
      </label>
    </>
  );
}
