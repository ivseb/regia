// La tabella del registro dei rischi. Il registro arriva intero: l'ordine delle righe si sceglie qui.
import { Link } from "@tanstack/react-router";
import type { RiskItem, RiskRegister } from "../../api/riskApi";
import { ScoreBadge } from "../../components/riskUi";
import { SortPicker, SortTh, type SortProps } from "../../components/sorting";
import { date } from "../../components/ui";
import { tr } from "../../i18n/core";
import { sortRows } from "../../lib/sorting";
import { matrixOf } from "./matrixRisks";

/** Che cosa si confronta per ogni colonna; il trattamento mette insieme gli uguali e poi guarda la scadenza. */
const columns = (r: RiskRegister): Record<string, (it: RiskItem) => (string | number | null)[]> => ({
  key: (it) => [it.key],
  title: (it) => [it.title],
  inherent: (it) => [it.inherent?.score ?? null],
  residual: (it) => [it.residual?.score ?? null],
  treatment: (it) => [it.treatment_name, it.treatment_due],
  phase: (it) => [r.phases.indexOf(it.phase)],
  owner: (it) => [it.owner],
});

export function RiskRegisterTable({ register: r, ...sorting }: SortProps & { register: RiskRegister }) {
  const rows = sortRows(r.items, sorting.sort, columns(r));
  return (
    <>
      <SortPicker
        {...sorting}
        className="lg:hidden"
        options={[
          { field: "title", label: tr("governance.risks.rischio") },
          { field: "inherent", label: tr("governance.riskdetail.inerente"), first: "desc" },
          { field: "residual", label: tr("governance.riskdetail.residuo"), first: "desc" },
          { field: "treatment", label: tr("governance.riskdetail.trattamento") },
          { field: "phase", label: tr("governance.risks.fase") },
          { field: "owner", label: tr("governance.riskdetail.holder") },
        ]}
      />
      <div className="min-w-0 overflow-x-auto">
        <table className="tab-schede ux-catalog w-full lg:min-w-[720px] border-collapse text-[13px]">
          <thead>
            <tr className="border-b-2 border-rule text-left">
              <SortTh
                {...sorting}
                field="key"
                label={tr("governance.compliance.chiave")}
                className="label py-1.5 pr-3"
              />
              <SortTh {...sorting} field="title" label={tr("governance.risks.rischio")} className="label px-3 py-1.5" />
              <SortTh
                {...sorting}
                field="inherent"
                label={tr("governance.riskdetail.inerente")}
                first="desc"
                className="label px-3 py-1.5"
              />
              <SortTh
                {...sorting}
                field="residual"
                label={tr("governance.riskdetail.residuo")}
                first="desc"
                className="label px-3 py-1.5"
              />
              <SortTh
                {...sorting}
                field="treatment"
                label={tr("governance.riskdetail.trattamento")}
                className="label px-3 py-1.5"
              />
              <SortTh {...sorting} field="phase" label={tr("governance.risks.fase")} className="label px-3 py-1.5" />
              <SortTh
                {...sorting}
                field="owner"
                label={tr("governance.riskdetail.holder")}
                className="label py-1.5 pl-3"
              />
            </tr>
          </thead>
          <tbody>
            {rows.map((it) => (
              <tr key={it.id} className="border-b border-hair align-baseline">
                <td data-l={tr("governance.compliance.chiave")} className="py-1.5 pr-3 font-mono text-[12px]">
                  <Link to="/e/$key" params={{ key: it.key }} className="text-accent no-underline hover:underline">
                    {it.key}
                  </Link>
                </td>
                <td data-l={tr("governance.risks.rischio")} className="px-3 py-1.5">
                  <span className="font-medium">{it.title}</span>
                  <span className="block text-[12px] text-muted">
                    {[it.category, it.targets.join(", ")].filter(Boolean).join(" · ")}
                    {it.controls > 0 && tr("governance.risks.controlli", { controls: it.controls })}
                  </span>
                </td>
                <td data-l={tr("governance.riskdetail.inerente")} className="px-3 py-1.5">
                  <ScoreBadge score={it.inherent} matrix={matrixOf(r, it)} compact />
                </td>
                <td data-l={tr("governance.riskdetail.residuo")} className="px-3 py-1.5">
                  {it.residual ? (
                    <ScoreBadge score={it.residual} matrix={matrixOf(r, it)} />
                  ) : (
                    <span className="text-muted">{tr("testing.qa.resPending")}</span>
                  )}
                </td>
                <td data-l={tr("governance.riskdetail.trattamento")} className="px-3 py-1.5">
                  {it.treatment_name || "—"}
                  {it.treatment_due && it.treatment !== "accept" && (
                    <span
                      className={`block text-[12px] tabular ${it.overdue ? "font-semibold text-danger" : "text-muted"}`}
                    >
                      {tr("governance.riskdetail.within_2", { date: date(it.treatment_due) })}
                    </span>
                  )}
                  {it.acceptance !== "none" && (
                    <span className="block text-[12px] text-muted">
                      {tr("governance.risks.accettazione", { acceptance: it.acceptance_name })}
                    </span>
                  )}
                </td>
                <td data-l={tr("governance.risks.fase")} className="px-3 py-1.5 text-muted">
                  {it.phase}
                </td>
                <td data-l={tr("governance.riskdetail.holder")} className="py-1.5 pl-3">
                  {it.owner ?? <span className="text-muted">—</span>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
