// Le regole in vigore di un ambiente, a frasi: che cosa ferma un rilascio, che cosa avvisa soltanto, e «Cambia».
import type { GatePolicy, GateRule } from "../../api/gateApi";
import { useT } from "../../i18n/react";
import { envLabel, ruleName } from "./gateConfigModel";
import { failsWhen } from "./gateRuleWords";

type Props = { env: string; policy?: GatePolicy; onChange?: (r: GateRule) => void };

export function GateSentences({ env, policy, onChange }: Props) {
  const t = useT();
  const name = envLabel(env);
  if (!policy) return <p className="m-0">{t("settings.gatevista.noRules", { env: name })}</p>;
  if (policy.mode === "off")
    return <p className="m-0 font-semibold">{t("settings.gatevista.offNow", { env: name })}</p>;
  const on = policy.rules.filter((r) => r.enabled);
  const off = policy.rules.filter((r) => !r.enabled);
  const block = policy.mode === "block" ? on.filter((r) => r.level === "block") : [];
  const warn = on.filter((r) => !block.includes(r));
  return (
    <div className="flex min-w-0 flex-col gap-4" data-testid="gate-frasi">
      {on.length === 0 && <p className="m-0 font-semibold">{t("settings.gatevista.nothing", { env: name })}</p>}
      <Group title={t("settings.gatevista.cannot", { env: name })} rules={block} onChange={onChange} tone="danger" />
      <Group
        title={t(policy.mode === "warn" ? "settings.gatevista.onlyWarns" : "settings.gatevista.warned", { env: name })}
        rules={warn}
        onChange={onChange}
        tone="flag"
      />
      {off.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("settings.gatevista.offRules", { names: off.map(ruleName).join(", ") })}
        </p>
      )}
    </div>
  );
}

function Group({
  title,
  rules,
  onChange,
  tone,
}: {
  title: string;
  rules: GateRule[];
  onChange?: Props["onChange"];
  tone: "danger" | "flag";
}) {
  const t = useT();
  if (rules.length === 0) return null;
  return (
    <section
      className={`flex min-w-0 flex-col gap-1 border-l-4 pl-3 ${tone === "danger" ? "border-danger" : "border-flag"}`}
      aria-label={title}
    >
      <h4 className="m-0 text-[15px] font-semibold">{title}</h4>
      <ul className="m-0 flex list-none flex-col p-0">
        {rules.map((r, i) => (
          <li
            key={r.id || i}
            className="flex min-w-0 items-baseline justify-between gap-3 border-b border-hair py-1.5 text-[13.5px] last:border-b-0"
          >
            <span className="min-w-0 [overflow-wrap:anywhere]">
              {failsWhen(r) || ruleName(r)}
              {!r.label && <span className="text-[12px] text-muted"> · {ruleName(r)}</span>}
            </span>
            {onChange && (
              <button
                type="button"
                className="touch-44 shrink-0 text-[12.5px] text-accent underline"
                aria-label={t("settings.gatevista.changeOf", { rule: ruleName(r) })}
                onClick={() => onChange(r)}
              >
                {t("settings.gatevista.change")}
              </button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
