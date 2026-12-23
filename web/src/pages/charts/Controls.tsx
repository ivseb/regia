// Le scelte di «Crea grafico»: sopra da che cosa si parte, a lato che cosa contare, come dividerlo e come mostrarlo.
// Ciò che la persona non può leggere non si propone.
import type { ReactNode } from "react";
import type { Me } from "../../api";
import type { ChartData } from "../../api/chartsApi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { cannotSplit, FORMS, OPTIONS, PERIODS, SOURCES, type ChartSource, type ChartSpec } from "../../lib/charts";
import { moduleOn, type ModuleKey } from "../../modules";
import { useMe } from "../../shell";
import { Choices } from "./Choices";
import { measureName, periodName } from "./labels";

type Props = {
  spec: ChartSpec;
  /** Il grafico di queste scelte, quando è arrivato. */
  data?: ChartData;
  onChange: (p: Partial<ChartSpec>) => void;
};

const MODULE: Record<ChartSource, ModuleKey> = {
  requests: "demand",
  projects: "projects",
  releases: "devsecops",
  hours: "work",
  vulnerabilities: "devsecops",
};

/** Le fonti che il server apre solo a chi legge tutta l'organizzazione; le altre contano ciò che la persona vede. */
const NEEDS_READ: ChartSource[] = ["projects", "releases", "hours"];

const holds = (me: Me | undefined, permission: string) =>
  (me?.active_tenant?.permissions ?? []).some((p) => p === "*" || p === "tenant.admin" || p === permission);

export function Sources({ spec, data, onChange }: Props) {
  const t = useT();
  const me = useMe().data;
  const reads = holds(me, "element.read");
  const sources = SOURCES.filter(
    (s) => s === spec.source || (moduleOn(me, MODULE[s]) && (reads || !NEEDS_READ.includes(s))),
  );
  // Chi vede solo le proprie ore non ha un team da scegliere.
  const filterable = data?.scope !== "own" || !!spec.filter;
  return (
    <div className="flex min-w-0 flex-wrap items-end gap-x-5 gap-y-3 border-b border-hair pb-4">
      <Labeled label={t("charts.from")}>
        <Select
          className="field"
          aria-label={t("charts.from")}
          value={spec.source}
          onChange={(e) => onChange({ source: e.target.value as ChartSource })}
        >
          {sources.map((s) => (
            <option key={s} value={s}>
              {t(`charts.source.${s}`)}
            </option>
          ))}
        </Select>
      </Labeled>
      {filterable && (
        <Labeled label={t(`charts.filter.${spec.source}`)}>
          <Select
            className="field"
            aria-label={t(`charts.filter.${spec.source}`)}
            value={spec.filter ?? "all"}
            onChange={(e) => onChange({ filter: e.target.value === "all" ? undefined : e.target.value })}
          >
            <option value="all">{t(`charts.filterAll.${spec.source}`)}</option>
            {(data?.filters ?? []).map((f) => (
              <option key={f.key} value={f.key}>
                {f.label}
              </option>
            ))}
          </Select>
        </Labeled>
      )}
      {spec.months && (
        <Labeled label={t("charts.period")}>
          <Select
            className="field"
            aria-label={t("charts.period")}
            value={String(spec.months)}
            onChange={(e) => onChange({ months: Number(e.target.value) })}
          >
            {PERIODS.map((n) => (
              <option key={n} value={String(n)}>
                {periodName(n)}
              </option>
            ))}
          </Select>
        </Labeled>
      )}
    </div>
  );
}

function Labeled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-[0_1_260px] flex-col gap-1 max-sm:flex-[1_1_100%]">
      <span className="text-[14px] font-semibold">{label}</span>
      {children}
    </div>
  );
}

export function Controls({ spec, data, onChange }: Props) {
  const t = useT();
  const costs = holds(useMe().data, "finance.read");
  const { measures, by, without } = OPTIONS[spec.source];
  const readable = measures.filter(
    (m) => m === spec.measure || (!data?.locked?.includes(m) && (m !== "cost" || costs)),
  );
  // Con le sole proprie ore, dividere per persona o per team darebbe una barra sola.
  const splits = by.filter((b) => b === spec.by || data?.scope !== "own" || (b !== "person" && b !== "team"));
  const blocked = without?.[spec.measure] && splits.some((b) => cannotSplit(spec, b));
  return (
    <div className="flex min-w-0 flex-col gap-6">
      <Choices
        wide
        title={t("charts.what")}
        value={spec.measure}
        options={readable.map((m) => ({ value: m, label: measureName({ source: spec.source, measure: m }) }))}
        onChange={(measure) => onChange({ measure })}
      />
      <Choices
        title={t("charts.split")}
        value={spec.by}
        options={splits.map((b) => ({ value: b, label: t(`charts.by.${b}`), disabled: cannotSplit(spec, b) }))}
        onChange={(b) => onChange({ by: b })}
        note={blocked ? t(spec.measure === "failed" ? "charts.split.failed" : "charts.split.estimate") : undefined}
      />
      <Choices
        title={t("charts.show")}
        value={spec.form}
        options={FORMS.map((f) => ({
          value: f,
          label: t(`charts.form.${f}`),
          disabled: f === "line" && spec.by !== "month",
        }))}
        onChange={(form) => onChange({ form })}
        note={spec.by === "month" ? undefined : t("charts.lineHint")}
      />
    </div>
  );
}
