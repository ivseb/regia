import { useQuery } from "@tanstack/react-query";
import type { OrgUnitNode, UnitVisibility } from "../../api";
import { assignmentsApi } from "../../api/assignmentsApi";
import { OptionSelect } from "../../components/select";
import { useT } from "../../i18n/react";
import { Field } from "../budget/budget-ui";

export type UnitAccessValue = { visibility: UnitVisibility; member_role_id: string };

const VISIBILITY: UnitVisibility[] = ["restricted", "summary", "open"];

// Chi vede il lavoro dell'unità senza incarichi e che ruolo ha chi ne fa parte. I ruoli proposti
// sono quelli che valgono su un'unità; il server ricontrolla.
export function UnitAccessFields({
  unit,
  value,
  onChange,
}: {
  unit: OrgUnitNode;
  value: UnitAccessValue;
  onChange: (v: UnitAccessValue) => void;
}) {
  const t = useT();
  const roles = useQuery({ queryKey: ["assignments", "unit", unit.id], queryFn: () => assignmentsApi.ofUnit(unit.id) });
  return (
    <>
      <Field label={t("assignments.visibility.label")}>
        <OptionSelect
          value={value.visibility}
          onChange={(v) => onChange({ ...value, visibility: v as UnitVisibility })}
          options={VISIBILITY.map((v) => ({ value: v, label: t(`assignments.visibility.${v}`) }))}
        />
      </Field>
      <Field label={t("assignments.memberRole")}>
        <OptionSelect
          value={value.member_role_id}
          onChange={(v) => onChange({ ...value, member_role_id: v })}
          noneLabel={t("assignments.memberRoleNone")}
          options={(roles.data?.roles ?? []).map((r) => ({ value: r.id, label: r.name }))}
        />
      </Field>
      <p className="m-0 text-sm text-muted sm:col-span-2 lg:col-span-4">
        {t(`assignments.visibility.${value.visibility}Hint`)}
        {unit.kind === "company" && <> {t("assignments.companyRoleHint")}</>}
      </p>
    </>
  );
}
