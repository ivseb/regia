// Le righe della tabella di una freccia: che cosa serve, chi ci pensa, entro quando, e se manca.
import type { ReactNode } from "react";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { capital, listed, quoted, type Panel } from "./context";
import { GateForm } from "./GateForm";
import { same } from "./model";
import { Value } from "./parts";
import { alsoAt, asksBudget, asksReviews, setMode, type Mode, type Need } from "./steps";

/** Una riga della tabella; al telefono ogni valore ha davanti la sua etichetta. */
export function Row({
  what,
  who,
  within,
  missing,
  children,
}: {
  what: ReactNode;
  who: ReactNode;
  within: ReactNode;
  missing: ReactNode;
  children?: ReactNode;
}) {
  const t = useT();
  const cell = (label: string, v: ReactNode) =>
    v === null ? (
      <span className="hidden md:block" />
    ) : (
      <span className="flex min-w-0 flex-wrap items-center gap-x-2 text-[14px]">
        <span className="text-[13px] text-muted md:sr-only">{label}:</span>
        <span className="min-w-0 [overflow-wrap:anywhere]">{v}</span>
      </span>
    );
  return (
    <li className="border-t border-hair py-1" data-testid="serve">
      <div className="grid grid-cols-1 items-center gap-x-4 gap-y-1 md:grid-cols-[minmax(0,2fr)_minmax(0,1.4fr)_minmax(0,1.1fr)_210px]">
        <span className="min-w-0 text-[15px] font-semibold [overflow-wrap:anywhere]">{what}</span>
        {cell(t("elementPanel.step.who"), who)}
        {cell(t("elementPanel.step.within"), within)}
        {cell(t("elementPanel.step.missing"), missing)}
      </div>
      {children}
    </li>
  );
}

/** Un controllo o un dato che serve: chi ci pensa, entro quando e che cosa succede se manca. */
export function NeedRow({
  p,
  need,
  from,
  to,
  step,
  open,
  toggle,
}: {
  p: Panel;
  need: Need;
  from: string;
  to: string;
  step: number;
  open: boolean;
  toggle: () => void;
}) {
  const t = useT();
  const d = p.s.def;
  const off = need.mode === "off";
  const limit = d.phases.find((x) => same(x.name, from))?.max_days;
  const reviews = !!need.gate && asksReviews(need.gate);
  const within = off
    ? null
    : reviews
      ? t("elementPanel.step.ownDeadline")
      : limit
        ? t("elementPanel.step.phaseDeadline", { count: limit, phase: from })
        : t("elementPanel.step.noDeadline");
  const shared = need.gate && !off ? alsoAt(d, need.gate.key, d.transitions[step]) : [];
  return (
    <Row
      what={
        off ? (
          <span className="font-normal text-muted line-through">{need.name}</span>
        ) : need.gate && p.canPath ? (
          <Value open={open} onClick={toggle}>
            {need.name}
          </Value>
        ) : (
          <span className="inline-flex min-h-11 items-center">
            {need.gate ? need.name : t("elementPanel.step.field", { name: need.name })}
          </span>
        )
      }
      who={off ? null : whoOf(p, need, step)}
      within={within}
      missing={
        p.canPath && (!need.field || p.canFields) ? (
          <Select
            className="field"
            value={need.mode}
            aria-label={t("elementPanel.step.ifMissing", { name: need.name })}
            onChange={(e) => p.edit((s) => setMode(s, p.base, from, to, need, e.target.value as Mode))}
          >
            {need.modes.map((m) => (
              <option key={m} value={m}>
                {t(`elementPanel.step.mode.${m}`)}
              </option>
            ))}
          </Select>
        ) : (
          t(`elementPanel.step.mode.${need.mode}`)
        )
      }
    >
      {shared.length > 0 && (
        <p className="m-0 pb-1 text-[13px] text-muted">
          {t("elementPanel.step.shared", { phases: listed(shared.map(quoted)) })}
        </p>
      )}
      {open && need.gate && <GateForm p={p} gate={need.gate} />}
    </Row>
  );
}

/** Chi se ne occupa: i ruoli scelti sul controllo, altrimenti quello che si sa già dal resto della configurazione. */
function whoOf(p: Panel, need: Need, step: number): string {
  const name = (k: string) => p.meta.roles.find((r) => r.key === k)?.name ?? k;
  if (need.gate?.roles?.length) return capital(listed(need.gate.roles.map(name), true));
  if (need.gate && asksReviews(need.gate)) return tr("elementPanel.step.whoReviews");
  if (need.gate && asksBudget(need.gate)) return tr("elementPanel.step.whoBudget");
  const roles = p.s.def.transitions[step].roles;
  return roles?.length ? capital(listed(roles.map(name), true)) : tr("elementPanel.step.whoMoves");
}
