import { failsWhen } from "./gateRuleWords";
// Una regola del gate: accesa o spenta, se blocca o avvisa, e i suoi parametri.
import { Select } from "../../components/select";
import { useEffect, useRef, useState } from "react";
import {
  RULE_HELP,
  RULE_NAMES,
  codeFindingsParams,
  qualityParams,
  testsParams,
  type ChangeServiceNow,
  type GateConfig,
  type GateRule,
} from "../../api/gateApi";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { CodeFindingsFields } from "./CodeFindingsFields";
import { asNum, asStr, asList } from "./gateParams";
import {
  ServiceNowApproval,
  PhaseAdder,
  PhaseChoices,
  ChecksField,
  TestsFields,
  QualityFields,
} from "./GateRuleFields";
import { WindowFields } from "./GateWindowFields";

/** La regola chiesta con «Cambia»: `n` cresce a ogni richiesta, così la stessa regola si riapre. */
export type AskedRule = { id: string; n: number };

export function RuleEditor({
  rule,
  cfg,
  disabled,
  startOpen = false,
  asked = 0,
  onChange,
  onRemove,
}: {
  rule: GateRule;
  cfg: GateConfig;
  disabled: boolean;
  startOpen?: boolean;
  asked?: number;
  onChange: (r: GateRule) => void;
  onRemove: () => void;
}) {
  const t = useT();
  // Una riga compatta: i parametri si aprono a richiesta; una regola appena aggiunta parte aperta.
  const [open, setOpen] = useState(startOpen);
  const row = useRef<HTMLDivElement>(null);
  const [seen, setSeen] = useState(0);
  if (asked !== seen) {
    setSeen(asked);
    if (asked > 0) setOpen(true);
  }
  useEffect(() => {
    if (asked === 0) return;
    row.current?.scrollIntoView({ block: "center" });
    row.current?.focus({ preventScroll: true });
  }, [asked]);
  const p = rule.params ?? {};
  const set = (patch: Record<string, unknown>) => onChange({ ...rule, params: { ...p, ...patch } });
  return (
    <div ref={row} tabIndex={-1} className="flex flex-col gap-2 border-b border-hair py-3 outline-none">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            disabled={disabled}
            checked={rule.enabled}
            onChange={(e) => onChange({ ...rule, enabled: e.target.checked })}
          />
          <span className="font-semibold">{RULE_NAMES[rule.kind]}</span>
        </label>
        <Select
          className="field w-auto py-1 text-[12.5px]"
          aria-label={t("settings.gate.ruleNotMet", { rule: RULE_NAMES[rule.kind] })}
          disabled={disabled || !rule.enabled}
          value={rule.level}
          onChange={(e) => onChange({ ...rule, level: e.target.value as GateRule["level"] })}
        >
          <option value="block">{t("settings.gate.blocca")}</option>
          <option value="warn">{t("settings.gate.notifyOnly")}</option>
        </Select>
        <span className="ml-auto flex items-center gap-3">
          <button
            type="button"
            className="touch-44 inline-flex items-center text-[12.5px] text-accent underline"
            aria-expanded={open}
            data-testid={`gate-regola-apri-${rule.kind}`}
            onClick={() => setOpen((v) => !v)}
          >
            {open ? t("settings.gate.closeParameters") : t("settings.gate.openParameters")}
          </button>
          {!disabled && (
            <button className="text-[12px] text-muted underline" onClick={onRemove}>
              {t("settings.common.drop")}
            </button>
          )}
        </span>
      </div>
      {!open && (
        <p
          className="m-0 pl-6 text-[12.5px] text-muted [overflow-wrap:anywhere]"
          data-testid={`gate-regola-sintesi-${rule.kind}`}
        >
          {ruleSummary(rule)}
        </p>
      )}
      {open && <p className="m-0 pl-6 text-[12.5px] text-muted">{RULE_HELP[rule.kind]}</p>}
      {open && rule.enabled && (
        <div className="flex min-w-0 flex-col gap-2.5 pl-6">
          {rule.kind === "vulnerabilities" && (
            <>
              <label className="flex flex-wrap items-center gap-2 text-[13px]">
                {t("settings.gate.doNotAllow")}
                <Select
                  className="field w-auto py-1"
                  disabled={disabled}
                  value={asStr(p.severity, "high")}
                  onChange={(e) => set({ severity: e.target.value })}
                >
                  <option value="critical">{t("settings.gate.criticalCves")}</option>
                  <option value="high">{t("settings.gate.criticalAndHighCves")}</option>
                  <option value="medium">{t("settings.gate.criticalHighMediumCves")}</option>
                </Select>
                {t("settings.common.beyond")}
                <input
                  className="field w-16 py-1 font-mono"
                  inputMode="numeric"
                  disabled={disabled}
                  aria-label={t("settings.gate.howManyAreTolerated")}
                  value={asNum(p.max, 0)}
                  onChange={(e) => set({ max: Number(e.target.value.replace(/\D/g, "")) || 0 })}
                />
              </label>
              <label className="flex items-center gap-2 text-[13px]">
                <input
                  type="checkbox"
                  disabled={disabled}
                  checked={p.only_fixable === true}
                  onChange={(e) => set({ only_fixable: e.target.checked })}
                />
                {t("settings.gate.countsOnlyThoseWith")}
              </label>
              <label className="flex items-center gap-2 text-[13px]">
                <input
                  type="checkbox"
                  disabled={
                    disabled ||
                    asNum(p.max_age_days, 0) > 0 ||
                    p.require_digest === true ||
                    asList<string>(p.sources).length > 0
                  }
                  checked={
                    p.require_report === true ||
                    asNum(p.max_age_days, 0) > 0 ||
                    p.require_digest === true ||
                    asList<string>(p.sources).length > 0
                  }
                  onChange={(e) => set({ require_report: e.target.checked })}
                />
                {t("settings.gate.withoutScanOfThe")}
              </label>
              <label className="flex flex-col gap-1">
                {t("oversight.age")}
                <input
                  className="field max-w-36"
                  type="number"
                  disabled={disabled}
                  min={0}
                  max={3650}
                  value={asNum(p.max_age_days, 0)}
                  onChange={(e) => set({ max_age_days: Number(e.target.value) })}
                />
              </label>
              <label className="flex min-w-0 flex-col gap-1">
                {t("oversight.sources")}
                <input
                  className="field"
                  disabled={disabled}
                  defaultValue={asList<string>(p.sources).join(", ")}
                  onChange={(e) =>
                    set({
                      sources: e.target.value
                        .split(",")
                        .map((x) => x.trim())
                        .filter(Boolean),
                    })
                  }
                />
              </label>
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  disabled={disabled}
                  checked={p.require_digest === true}
                  onChange={(e) => set({ require_digest: e.target.checked })}
                />
                {t("oversight.digest")}
              </label>
            </>
          )}
          {rule.kind === "change_approved" && (
            <>
              <fieldset className="m-0 flex min-w-0 flex-wrap gap-x-4 gap-y-1.5 border-0 p-0" disabled={disabled}>
                <legend className="mb-1 p-0 text-[12.5px] text-muted">{t("settings.gate.changeIsApproved")}</legend>
                {PhaseChoices(cfg, asList<string>(p.phases)).map((ph) => (
                  <label key={ph} className="flex items-center gap-1.5 text-[13px]">
                    <input
                      type="checkbox"
                      checked={asList<string>(p.phases).includes(ph)}
                      onChange={(e) =>
                        set({
                          phases: e.target.checked
                            ? [...asList<string>(p.phases), ph]
                            : asList<string>(p.phases).filter((x) => x !== ph),
                        })
                      }
                    />
                    {ph}
                  </label>
                ))}
              </fieldset>
              <PhaseAdder
                disabled={disabled}
                phases={asList<string>(p.phases)}
                onChange={(phases) => set({ phases })}
              />
              <label className="flex items-center gap-2 text-[13px]">
                <input
                  type="checkbox"
                  disabled={disabled}
                  checked={p.require_change === true}
                  onChange={(e) => set({ require_change: e.target.checked })}
                />
                {t("settings.gate.withoutLinkedRequest")}
              </label>
              <ServiceNowApproval
                value={asStr(p.servicenow, "") as ChangeServiceNow}
                phases={asList<string>(p.phases).length}
                disabled={disabled}
                onChange={(v) => set({ servicenow: v || undefined })}
              />
            </>
          )}
          {rule.kind === "checks" && (
            <>
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  disabled={disabled}
                  checked={p.require_commit === true}
                  onChange={(e) => set({ require_commit: e.target.checked })}
                />
                {t("oversight.commit")}
              </label>
              <label className="flex flex-col gap-1">
                {t("oversight.checkAge")}
                <input
                  className="field max-w-36"
                  type="number"
                  disabled={disabled}
                  min={0}
                  max={3650}
                  value={asNum(p.max_age_days, 0)}
                  onChange={(e) => set({ max_age_days: Number(e.target.value) })}
                />
              </label>
              <ChecksField
                names={asList<string>(p.names)}
                known={cfg.evidence.check_names}
                disabled={disabled}
                onChange={(names) => set({ names })}
              />
            </>
          )}
          {rule.kind === "code_findings" && (
            <CodeFindingsFields
              p={codeFindingsParams(p)}
              disabled={disabled}
              onChange={(x) => onChange({ ...rule, params: x })}
            />
          )}
          {rule.kind === "tests" && (
            <TestsFields p={testsParams(p)} disabled={disabled} onChange={(x) => onChange({ ...rule, params: x })} />
          )}
          {rule.kind === "code_quality" && (
            <QualityFields
              p={qualityParams(p)}
              disabled={disabled}
              onChange={(x) => onChange({ ...rule, params: x })}
            />
          )}
          {rule.kind === "window" && <WindowFields p={p} disabled={disabled} set={set} />}
          {(rule.kind === "acceptance" || rule.kind === "security_test") && (
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label">{t("settings.gate.onlyWhen")}</span>
              <input
                className="field font-mono text-[13px]"
                aria-label={t("settings.gate.onlyWhenOf", { rule: RULE_NAMES[rule.kind] })}
                disabled={disabled}
                value={asStr(p.when)}
                maxLength={500}
                onChange={(e) => set({ when: e.target.value || undefined })}
              />
              <span className="text-[12px] text-muted">
                {t(rule.kind === "security_test" ? "settings.gate.onlyWhenHelpSecurity" : "settings.gate.onlyWhenHelp")}
              </span>
            </label>
          )}
          {rule.kind === "condition" && (
            <div className="flex min-w-0 flex-col gap-2">
              <label className="flex flex-wrap items-center gap-2 text-[13px]">
                {t("settings.gate.appliesToData")}
                <Select
                  className="field w-auto py-1"
                  disabled={disabled}
                  value={asStr(p.on, "application")}
                  onChange={(e) => set({ on: e.target.value })}
                >
                  <option value="application">{t("settings.gate.ofApplication")}</option>
                  <option value="request">{t("settings.gate.ofRequest")}</option>
                </Select>
              </label>
              <ConditionBuilder
                label={t("settings.gate.thisMustBeTrue")}
                value={asStr(p.when)}
                onChange={(v) => set({ when: v })}
                facts={cfg.facts[asStr(p.on, "application") === "request" ? "business_request" : "application"] ?? []}
                sample={cfg.samples[asStr(p.on, "application") === "request" ? "business_request" : "application"]}
                type={asStr(p.on, "application") === "request" ? "business_request" : "application"}
                empty={t("settings.gate.chooseAtLeastOneField")}
              />
              <label className="flex flex-col gap-1">
                <span className="label">{t("settings.gate.whatDoYouCallItOptional")}</span>
                <input
                  className="field"
                  disabled={disabled}
                  value={rule.label ?? ""}
                  maxLength={200}
                  onChange={(e) => onChange({ ...rule, label: e.target.value })}
                  placeholder={t("settings.gate.exNoCriticalCve")}
                />
              </label>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/** La riga chiusa di una regola: quando dice no, o quando avvisa. */
function ruleSummary(rule: GateRule): string {
  const when = failsWhen(rule);
  if (!when) return RULE_HELP[rule.kind];
  return tr(rule.level === "block" ? "settings.gatevista.rowNo" : "settings.gatevista.rowWarn", { when });
}
