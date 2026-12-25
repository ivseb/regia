// Il reparto da cui arrivano le persone del gruppo: chi entra nel reparto entra nel gruppo, chi ne esce lo perde.
// Prima di confermare si vede chi entrerebbe e chi uscirebbe.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { orgApi } from "../../api";
import { adminApi, type AdminGroup } from "../../api/adminApi";
import { MutError } from "../../components/adminUi";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";
import { invalidateAll } from "./panel";

/** I nomi da mostrare per esteso; gli altri si contano. */
const SHOWN = 8;

export function GroupUnit({ group }: { group: AdminGroup }) {
  const t = useT();
  if (!group.unit) return <UnitForm group={group} />;
  return (
    <>
      <p className="m-0">
        {t(group.unit.include_sub ? "organization.source.unitLinkedSub" : "organization.source.unitLinked", {
          unit: group.unit.name,
        })}{" "}
        <Link to="/settings/organization" search={{ unit: group.unit.id }} className="text-accent underline">
          {t("organization.source.openUnit")}
        </Link>
      </p>
      <p className="m-0 text-[12.5px] text-muted">{t("organization.source.unitDecides")}</p>
    </>
  );
}

function UnitForm({ group }: { group: AdminGroup }) {
  const t = useT();
  const qc = useQueryClient();
  const [unit, setUnit] = useState("");
  const [sub, setSub] = useState(false);
  const units = useQuery({ queryKey: ["org", "units", "for-groups"], queryFn: () => orgApi.units() });
  const hasSub = (units.data?.items ?? []).some((u) => u.parent_id === unit);
  const withSub = sub && hasSub;
  const change = useQuery({
    queryKey: ["admin-groups", group.id, "unit", unit, withSub],
    queryFn: () => adminApi.previewGroupUnit(group.id, unit, withSub),
    enabled: !!unit,
  });
  const save = useMutation({
    mutationFn: () => adminApi.setGroupUnit(group.id, unit, withSub),
    onSuccess: () => invalidateAll(qc),
  });
  const names = (list: string[]) =>
    list.length > SHOWN
      ? t("organization.source.andMore", { names: list.slice(0, SHOWN).join(", "), count: list.length - SHOWN })
      : list.join(", ");
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (unit && change.data) save.mutate();
      }}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("organization.source.unitName")}</span>
        <EntitySelect
          kind="unit"
          className="field"
          aria-label={t("organization.source.unitName")}
          value={unit}
          onChange={setUnit}
        />
      </label>
      {hasSub && (
        <label className="flex min-h-9 items-center gap-2 max-md:min-h-11">
          <input type="checkbox" checked={sub} onChange={(e) => setSub(e.target.checked)} />
          {t("organization.source.unitSub")}
        </label>
      )}
      {change.data && (
        <div className="flex flex-col gap-1 text-[12.5px]" aria-live="polite">
          <span>
            {change.data.joining.length > 0
              ? t("organization.source.joining", { names: names(change.data.joining) })
              : t("organization.source.nobodyJoins")}
          </span>
          {change.data.leaving.length > 0 && (
            <span className="text-flag">{t("organization.source.leaving", { names: names(change.data.leaving) })}</span>
          )}
        </div>
      )}
      <span className="text-[12.5px] text-muted">{t("organization.source.unitDecides")}</span>
      <button className="btn btn-primary self-start py-1.5" disabled={!unit || !change.data || save.isPending}>
        {t("organization.source.useUnit")}
      </button>
      <MutError errors={[units.error, change.error, save.error]} />
    </form>
  );
}
