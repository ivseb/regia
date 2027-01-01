import type { ReactNode } from "react";
import { Lucchetto, NeedNote } from "../../components/Blocks";
import type { Drivers } from "../../components/drivers";
import { MoneyInput } from "../../components/MoneyInput";
import { EntitySelect, Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { changeQuarter, fieldKey, type DemandDataView, type DemandField, type DemandForm } from "./demandDataModel";
import { quarterLabel } from "./quarters";

type Props = {
  demand: DemandDataView;
  elementKey: string;
  form: DemandForm;
  change: (patch: Partial<DemandForm>) => void;
  fields: DemandField[];
  locked: boolean;
  drivers: Drivers;
  quarters: string[];
};

const isPeriod = (id: DemandField) => id === "from" || id === "to";
const isEstimate = (id: DemandField) => id === "low" || id === "high" || id === "days";

/** I campi liberi e quelli bloccati hanno le stesse etichette e la stessa disposizione. */
export function DemandDataFields({ demand, elementKey, form, change, fields, locked, drivers, quarters }: Props) {
  const t = useT();
  const quarter = (side: "from" | "to") => (
    <Select
      className="field"
      value={form[side]}
      disabled={locked || !!demand.period_from_plan}
      onChange={(e) => change(changeQuarter(form, side, e.target.value))}
    >
      <option value="">—</option>
      {quarters.map((q) => (
        <option key={q} value={q}>
          {quarterLabel(q, t)}
        </option>
      ))}
    </Select>
  );

  const inputs: Record<DemandField, { label: string; control: ReactNode }> = {
    unit: {
      label: t("work.elementsections.requestingUnit"),
      control: (
        <EntitySelect
          kind="unit"
          className="field"
          aria-label={t("work.elementsections.requestingUnit")}
          disabled={locked}
          value={form.unit}
          onChange={(unit) => change({ unit })}
          noneLabel="—"
          hints={
            demand.requesting_unit_id && demand.requesting_unit
              ? { [demand.requesting_unit_id]: demand.requesting_unit }
              : undefined
          }
        />
      ),
    },
    driver: {
      label: t("work.elementsections.driver"),
      control: (
        <Select
          className="field"
          value={form.driver}
          disabled={locked}
          onChange={(e) => change({ driver: e.target.value })}
        >
          <option value="">—</option>
          {drivers.active.map(({ key, name }) => (
            <option key={key} value={key}>
              {name}
            </option>
          ))}
        </Select>
      ),
    },
    deadline: {
      label: t("requestData.deadline"),
      control: (
        <input
          className="field"
          type="date"
          value={form.deadline}
          disabled={locked}
          onChange={(e) => change({ deadline: e.target.value })}
        />
      ),
    },
    desired: {
      label: t("work.elementsections.desiredDate"),
      control: (
        <input
          className="field"
          type="date"
          value={form.desired}
          disabled={locked}
          onChange={(e) => change({ desired: e.target.value })}
        />
      ),
    },
    from: { label: t("requestData.periodFrom"), control: quarter("from") },
    to: { label: t("requestData.periodTo"), control: quarter("to") },
    mandatory: {
      label: t("requestData.mandatoryLong"),
      control: (
        <input
          type="checkbox"
          checked={form.mandatory}
          disabled={locked}
          onChange={(e) => change({ mandatory: e.target.checked })}
        />
      ),
    },
    low: {
      label: t("work.elementsections.estimateMin"),
      control: <MoneyInput value={form.low} disabled={locked} onValue={(low) => change({ low })} />,
    },
    high: {
      label: t("work.elementsections.estimateMax"),
      control: <MoneyInput value={form.high} disabled={locked} onValue={(high) => change({ high })} />,
    },
    days: {
      label: t("work.elementsections.personDaysLabel"),
      control: (
        <input
          className="field tabular"
          inputMode="decimal"
          value={form.days}
          disabled={locked}
          onChange={(e) => change({ days: e.target.value })}
        />
      ),
    },
  };

  const field = (id: DemandField) => {
    const { label, control } = inputs[id];
    const key = fieldKey[id];
    const lock = locked && demand.locks?.[key];
    const need = isEstimate(id) && !locked && demand.needed?.[key];
    const inline = id === "mandatory";
    return (
      <div key={id} className={`flex flex-col gap-1 ${inline ? "sm:col-span-3" : ""}`}>
        {inline ? (
          <label className="flex items-center gap-2">
            {control}
            <span>{label}</span>
            {lock && <Lucchetto className="text-muted" />}
          </label>
        ) : (
          <label className="flex flex-col gap-1">
            <span className="label inline-flex items-center gap-1">
              {lock && <Lucchetto />}
              {label}
            </span>
            {control}
          </label>
        )}
        {lock && <span className="text-[12px] text-muted">{t("requestData.lockedUntil", { until: lock.until })}</span>}
        {need && <NeedNote need={need} elementKey={elementKey} compact />}
      </div>
    );
  };
  return (
    <>
      {fields.filter((id) => !isPeriod(id) && !isEstimate(id)).map(field)}
      {fields.some(isPeriod) && (
        <fieldset
          className="m-0 grid grid-cols-1 gap-3 border-0 border-t border-hair p-0 pt-3 sm:col-span-3 sm:grid-cols-3"
          data-testid="stima-nel-tempo"
        >
          <legend className="label float-left mb-1 w-full sm:col-span-3">{t("requestData.periodTitle")}</legend>
          {fields.filter(isPeriod).map(field)}
          {demand.period_from_plan && (
            <p className="m-0 text-[12.5px] text-muted sm:col-span-3">{t("requestData.periodFromPlan")}</p>
          )}
        </fieldset>
      )}
      {fields.some(isEstimate) && (
        <fieldset
          className="m-0 grid grid-cols-1 gap-3 border-0 border-t border-hair p-0 pt-3 sm:col-span-3 sm:grid-cols-3"
          data-testid="stima-dei-costi"
        >
          <legend className="label float-left mb-1 w-full sm:col-span-3">{t("summary.req.estimate")}</legend>
          {fields.filter(isEstimate).map(field)}
        </fieldset>
      )}
    </>
  );
}
