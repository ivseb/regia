import { roleLabel } from "../devsecops/RepositoryRoleField";
import { RULE_NAMES, type RuleKind } from "../../api/gateApi";
import { tr } from "../../i18n/core";
import { useD } from "./model";
import type { Preview } from "./CompanyEvidence";

type Policy = {
  days_by_severity_and_criticality: Record<string, Record<string, number | null>>;
  dora_percent: number;
  internet_percent: number;
  warning_days: number;
  auto_assign: boolean;
  max_exception_days: number;
};

export type RuntimeSettings = {
  vulnerabilities?: { using_default: boolean; effective: Policy; product_default?: Policy };
  configured_gates?: number;
  release_gates?: {
    environment: string;
    mode: "off" | "warn" | "block";
    enabled_rules: RuleKind[];
    warning_only_rules?: RuleKind[];
    override_allowed: boolean;
  }[];
};

export function SourceVersions({ evidence }: { evidence: Preview["evidence"] }) {
  const t = useD();
  return (
    <div className="ds-stack" data-testid="source-versions">
      {evidence.targets?.map((target) => {
        const ref = target.commit || target.branch || "HEAD";
        const file = evidence.files?.find((f) => f.repo === target.name && f.ref === ref);
        const live = evidence.production?.[target.name];
        const sha = file?.commit;
        return (
          <div key={target.name + ":" + ref} className="ds-stack">
            <small className="break-all">
              {[
                target.catalog_application,
                target.name,
                roleLabel(target.role),
                target.branch || (!target.commit && "HEAD"),
                (sha ?? target.commit)?.slice(0, 10),
              ]
                .filter(Boolean)
                .join(" · ")}
            </small>
            {target.application_version && (
              <small>
                {!sha
                  ? t("noComparison")
                  : !live
                    ? t("unknownProduction")
                    : live === sha
                      ? t("sameProduction")
                      : t("otherProduction") + " · " + live.slice(0, 10)}
              </small>
            )}
          </div>
        );
      })}
    </div>
  );
}

const levels = ["critical", "high", "medium", "low"] as const;
function PolicyDetails({ policy }: { policy: Policy }) {
  const t = useD();
  return (
    <div className="ds-stack">
      <strong>{t("matrixDays")}</strong>
      <small>{t("matrixOrder")}</small>
      {levels.map((level) => (
        <small key={level}>
          {t(level)} ·{" "}
          {[...levels, "none"].map((key) => policy.days_by_severity_and_criticality[level]?.[key] ?? "—").join(" / ")}
        </small>
      ))}
      <small>{tr("discovery.factors", { dora: policy.dora_percent, internet: policy.internet_percent })}</small>
      <small>
        {t("warningDays")} · {policy.warning_days}
      </small>
      <small>
        {t("exceptionDays")} · {policy.max_exception_days}
      </small>
      <small>
        {t("autoAssignment")} · {t(policy.auto_assign ? "enabledSetting" : "disabledSetting")}
      </small>
    </div>
  );
}

export function EffectiveSettings({ value }: { value: RuntimeSettings }) {
  const t = useD();
  const v = value.vulnerabilities;
  const mode = { off: t("gateOff"), warn: t("gateWarning"), block: t("gateBlock") };
  return (
    <section className="ds-stack" data-testid="effective-settings">
      <strong>{t("tenantRules")}</strong>
      {v && (
        <>
          <small>
            {t(v.using_default ? "basePolicy" : "customPolicy")} · {t("criticalDays")}{" "}
            {v.effective.days_by_severity_and_criticality.critical?.critical ?? "—"}
          </small>
          <details>
            <summary>{t("currentPolicy")}</summary>
            <PolicyDetails policy={v.effective} />
          </details>
          {v.product_default && (
            <details>
              <summary>{t("basePolicy")}</summary>
              <PolicyDetails policy={v.product_default} />
            </details>
          )}
        </>
      )}
      {value.configured_gates === 0 && <small>{t("noGates")}</small>}
      {!!value.configured_gates && (
        <details>
          <summary>
            {t("activeGates")} · {value.release_gates?.length} / {value.configured_gates}
          </summary>
          {value.release_gates?.map((gate, i) => (
            <div key={i} className="ds-stack">
              <strong className="break-all">
                {gate.environment && gate.environment !== "*" ? gate.environment : t("anyEnvironment")} ·{" "}
                {mode[gate.mode]}
              </strong>
              <small>
                {t("gateOverride")} · {t(gate.override_allowed ? "enabledSetting" : "disabledSetting")}
              </small>
              {!!gate.enabled_rules.length && (
                <small className="break-all">
                  {gate.enabled_rules
                    .map(
                      (rule, i) =>
                        (RULE_NAMES[rule] ?? rule) +
                        (i >= gate.enabled_rules.length - (gate.warning_only_rules?.length ?? 0)
                          ? " (" + t("gateWarning") + ")"
                          : ""),
                    )
                    .join(" · ")}
                </small>
              )}
            </div>
          ))}
        </details>
      )}
    </section>
  );
}
