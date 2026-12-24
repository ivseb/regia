// I parametri delle regole su change, controlli, test e qualità del codice.
import { Select } from "../../components/select";
import { useState } from "react";
import {
  type QualityParams,
  checkLabel,
  type DefectsSeverity,
  type ChangeServiceNow,
  type GateConfig,
  type TestsParams,
} from "../../api/gateApi";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";

// Come conta l'approvazione della change request letta da ServiceNow (sola lettura).
export function ServiceNowApproval({
  value,
  phases,
  disabled,
  onChange,
}: {
  value: ChangeServiceNow;
  phases: number;
  disabled: boolean;
  onChange: (v: ChangeServiceNow) => void;
}) {
  const t = useT();
  const help =
    value === "accept"
      ? t("servicenow.gate.helpAccept")
      : value === "require"
        ? t("servicenow.gate.helpRequire")
        : t("servicenow.gate.helpNone");
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label className="flex flex-wrap items-center gap-2 text-[13px]">
        {t("servicenow.gate.label")}
        <Select
          className="field w-auto max-w-full py-1"
          disabled={disabled}
          value={value}
          onChange={(e) => onChange(e.target.value as ChangeServiceNow)}
        >
          <option value="">{t("servicenow.gate.none")}</option>
          <option value="accept">{t("servicenow.gate.accept")}</option>
          <option value="require">{t("servicenow.gate.require")}</option>
        </Select>
      </label>
      <p className={`m-0 text-[12.5px] ${value === "" && phases === 0 ? "text-flag" : "text-muted"}`}>{help}</p>
    </div>
  );
}

export function PhaseAdder({
  phases,
  disabled,
  onChange,
}: {
  phases: string[];
  disabled: boolean;
  onChange: (p: string[]) => void;
}) {
  const t = useT();
  const [v, setV] = useState("");
  return (
    <span className="flex items-center gap-2">
      <input
        className="field w-44 py-1"
        aria-label={t("settings.gate.anotherStage")}
        placeholder={t("settings.gate.anotherStage2")}
        disabled={disabled}
        value={v}
        onChange={(e) => setV(e.target.value)}
      />
      <button
        type="button"
        className="btn py-1"
        disabled={disabled || v.trim() === ""}
        onClick={() => {
          if (!phases.includes(v.trim())) onChange([...phases, v.trim()]);
          setV("");
        }}
      >
        {t("settings.common.add")}
      </button>
    </span>
  );
}

export function PhaseChoices(cfg: GateConfig, chosen: string[]): string[] {
  const names = cfg.request_phases.map((x) => x.name);
  return [...names, ...chosen.filter((c) => !names.includes(c))];
}

export function ChecksField({
  names,
  known,
  disabled,
  onChange,
}: {
  names: string[];
  known: string[];
  disabled: boolean;
  onChange: (n: string[]) => void;
}) {
  const t = useT();
  const [extra, setExtra] = useState("");
  const options = [...known, ...names.filter((n) => !known.includes(n))];
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0" disabled={disabled}>
      <legend className="mb-1 p-0 text-[12.5px] text-muted">{t("settings.gate.mustBePassedIn")}</legend>
      <div className="flex flex-wrap gap-x-4 gap-y-1.5">
        {options.length === 0 && (
          <span className="text-[12.5px] text-muted">{t("settings.gate.noControlReceivedYet")}</span>
        )}
        {options.map((n) => (
          <label key={n} className="flex items-center gap-1.5 text-[13px]">
            <input
              type="checkbox"
              checked={names.includes(n)}
              onChange={(e) => onChange(e.target.checked ? [...names, n] : names.filter((x) => x !== n))}
            />
            <span>
              {checkLabel(n)}
              {checkLabel(n) !== n && <span className="font-mono text-[11.5px] text-muted"> {n}</span>}
            </span>
          </label>
        ))}
      </div>
      <span className="flex items-center gap-2">
        <input
          className="field w-44 py-1 font-mono"
          aria-label={t("settings.gate.otherControl")}
          placeholder={t("settings.gate.otherControl2")}
          value={extra}
          onChange={(e) => setExtra(e.target.value)}
        />
        <button
          type="button"
          className="btn py-1"
          disabled={extra.trim() === ""}
          onClick={() => {
            const n = extra.trim().toLowerCase();
            if (!names.includes(n)) onChange([...names, n]);
            setExtra("");
          }}
        >
          {t("settings.common.add")}
        </button>
      </span>
    </fieldset>
  );
}

const SEVERITY_OPTIONS: { key: DefectsSeverity; label: () => string }[] = [
  { key: "critical", label: () => tr("alm.gate.defects.critical") },
  { key: "high", label: () => tr("alm.gate.defects.high") },
  { key: "medium", label: () => tr("alm.gate.defects.medium") },
  { key: "low", label: () => tr("alm.gate.defects.low") },
  { key: "", label: () => tr("alm.gate.defects.none") },
];

/** Soglie della regola sui test del change: si mandano sempre tutte (una chiave mancante vale zero sul server). */
export function TestsFields({
  p,
  disabled,
  onChange,
}: {
  p: TestsParams;
  disabled: boolean;
  onChange: (p: TestsParams) => void;
}) {
  const t = useT();
  const set = (patch: Partial<TestsParams>) => onChange({ ...p, ...patch });
  const num = (v: string, max: number) => Math.min(max, Number(v.replace(/\D/g, "")) || 0);
  return (
    <div className="flex min-w-0 flex-col gap-2.5">
      <div className="flex flex-wrap gap-x-5 gap-y-2">
        <label className="flex items-center gap-2 text-[13px]">
          {t("alm.gate.maxFailed")}
          <input
            className="field w-16 py-1 font-mono"
            inputMode="numeric"
            disabled={disabled}
            value={p.max_failed}
            onChange={(e) => set({ max_failed: num(e.target.value, 100000) })}
          />
        </label>
        <label className="flex items-center gap-2 text-[13px]">
          {t("alm.gate.minExecuted")}
          <input
            className="field w-16 py-1 font-mono"
            inputMode="numeric"
            disabled={disabled}
            value={p.min_executed_pct}
            onChange={(e) => set({ min_executed_pct: num(e.target.value, 100) })}
          />
        </label>
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <label className="flex items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            disabled={disabled}
            checked={p.max_blocked !== null}
            onChange={(e) => set({ max_blocked: e.target.checked ? 0 : null })}
          />
          {t("alm.gate.countBlocked")}
        </label>
        {p.max_blocked !== null && (
          <label className="flex items-center gap-2 text-[13px]">
            {t("alm.gate.maxBlocked")}
            <input
              className="field w-16 py-1 font-mono"
              inputMode="numeric"
              disabled={disabled}
              value={p.max_blocked}
              onChange={(e) => set({ max_blocked: num(e.target.value, 100000) })}
            />
          </label>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <label className="flex flex-wrap items-center gap-2 text-[13px]">
          {t("alm.gate.defects")}
          <Select
            className="field w-auto max-w-full py-1"
            disabled={disabled}
            value={p.defects_severity}
            onChange={(e) => set({ defects_severity: e.target.value as DefectsSeverity })}
          >
            {SEVERITY_OPTIONS.map((o) => (
              <option key={o.key} value={o.key}>
                {o.label()}
              </option>
            ))}
          </Select>
        </label>
        {p.defects_severity !== "" && (
          <label className="flex items-center gap-2 text-[13px]">
            {t("alm.gate.maxDefects")}
            <input
              className="field w-16 py-1 font-mono"
              inputMode="numeric"
              disabled={disabled}
              value={p.max_open_defects}
              onChange={(e) => set({ max_open_defects: num(e.target.value, 100000) })}
            />
          </label>
        )}
      </div>
      <label className="flex items-center gap-2 text-[13px]">
        <input
          type="checkbox"
          disabled={disabled}
          checked={p.require_results}
          onChange={(e) => set({ require_results: e.target.checked })}
        />
        {t("alm.gate.requireResults")}
      </label>
    </div>
  );
}

/** Regola «Qualità del codice»: il quality gate di Sonar (connettore in sola lettura). */
export function QualityFields({
  p,
  disabled,
  onChange,
}: {
  p: QualityParams;
  disabled: boolean;
  onChange: (p: QualityParams) => void;
}) {
  const t = useT();
  const set = (patch: Partial<QualityParams>) => onChange({ ...p, ...patch });
  return (
    <div className="flex min-w-0 flex-col gap-2.5">
      <label className="flex flex-wrap items-center gap-2 text-[13px]">
        {t("sonar.gate.maxAge")}
        <input
          className="field w-20 py-1 font-mono"
          inputMode="numeric"
          disabled={disabled}
          value={p.max_age_days}
          onChange={(e) => set({ max_age_days: Math.min(3650, Number(e.target.value.replace(/\D/g, "")) || 0) })}
        />
      </label>
      <span className="text-[12px] text-muted">{t("sonar.gate.maxAgeHelp")}</span>
      <label className="flex items-center gap-2 text-[13px]">
        <input
          type="checkbox"
          disabled={disabled}
          checked={p.require_analysis}
          onChange={(e) => set({ require_analysis: e.target.checked })}
        />
        {t("sonar.gate.requireAnalysis")}
      </label>
    </div>
  );
}
