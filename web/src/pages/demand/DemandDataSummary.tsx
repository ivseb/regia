import { useDrivers } from "../../components/drivers";
import { date, euro, euroRange } from "../../components/ui";
import { useT } from "../../i18n/react";
import { DataRows, type DataRow } from "./DataRows";
import { type DemandDataView, type CanCorrect } from "./demandDataModel";
import { periodLabel } from "./quarters";

type Props = {
  demand: DemandDataView;
  elementKey: string;
  canCorrect: CanCorrect;
  onCorrect: (id: string) => void;
};

export function DemandDataSummary({ demand, elementKey, canCorrect, onCorrect }: Props) {
  const t = useT();
  const drivers = useDrivers();
  const locks = demand.locks ?? {};
  const row = (id: string, name: string, value: string, ...keys: string[]): DataRow => ({
    id,
    name,
    value,
    locks: keys.map((key) => locks[key]).filter(Boolean),
  });
  const days = demand.estimate_effort_days;
  const rows: DataRow[] = [
    row("unit", t("work.elementsections.requestingUnit"), demand.requesting_unit ?? "—", "unit"),
    row("driver", t("work.elementsections.driver"), demand.driver ? drivers.name(demand.driver) : "—", "driver"),
    row(
      "mandatory",
      t("requestData.mandatory"),
      demand.is_mandatory ? t("requestData.yes") : t("requestData.no"),
      "mandatory",
    ),
    row("deadline", t("requestData.deadline"), date(demand.regulatory_deadline), "regulatory_deadline"),
    row("desired", t("work.elementsections.desiredDate"), date(demand.desired_date), "desired_date"),
    row("period", t("requestData.period"), periodLabel(demand.period_from, demand.period_to, t) || "—", "period"),
    row(
      "estimate",
      t("work.elementsections.estimate"),
      euroRange(demand.estimate_low_cents, demand.estimate_high_cents),
      "estimate_min",
      "estimate_max",
    ),
    row(
      "days",
      t("work.elementsections.effort"),
      days != null ? t("work.elementsections.personDays", { count: days }) : "—",
      "person_days",
    ),
  ];
  if (demand.approved_cents != null) rows.push(row("approved", t("requestData.approved"), euro(demand.approved_cents)));
  // Una riga facoltativa vuota resta visibile quando permette una correzione sul posto.
  const visible = rows.filter((item) => {
    const optional =
      (item.id === "deadline" && !demand.regulatory_deadline && !demand.is_mandatory) ||
      (item.id === "days" && days == null);
    return !optional || item.locks.some(canCorrect);
  });
  return <DataRows rows={visible} elementKey={elementKey} can={canCorrect} onCorrect={onCorrect} />;
}
