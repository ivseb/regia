import { useMutation } from "@tanstack/react-query";
import type { OrgUnitNode } from "../../api";
import { reviewsApi, type AdviceArea } from "../../api/reviewsApi";
import { OptionSelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { SideSheet } from "./SideSheet";

// Il valore dell'elenco che vuol dire «questo parere non lo chiediamo»: non è l'id di un'unità.
const NOT_NEEDED = "not-needed";

/** Chi dà ogni parere: un'unità che c'è già, «da assegnare», oppure «da noi non serve». */
export function AdvicePanel({
  areas,
  items,
  onChanged,
  onClose,
}: {
  areas: AdviceArea[];
  items: OrgUnitNode[];
  onChanged: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const save = useMutation({
    mutationFn: ({ key, value }: { key: string; value: string }) =>
      reviewsApi.updateArea(key, value === NOT_NEEDED ? { needed: false } : { needed: true, unit_id: value }),
    onSuccess: onChanged,
  });
  const units = items
    .filter((u) => !u.archived && u.kind !== "supplier")
    .map((u) => ({ value: u.id, label: u.name, detail: u.path === u.name ? undefined : u.path }));
  return (
    <SideSheet title={t("organization.advice.title")} onClose={onClose}>
      <p className="m-0 text-[13px] text-muted">{t("organization.advice.intro")}</p>
      <ErrorNote error={save.error} />
      <ul className="m-0 grid list-none gap-5 p-0">
        {areas.map((a) => (
          <li key={a.key} className="grid gap-1.5">
            <strong>{a.name}</strong>
            <OptionSelect
              aria-label={t("organization.advice.who", { name: a.name })}
              value={a.needed ? a.unit_id : NOT_NEEDED}
              onChange={(value) => save.mutate({ key: a.key, value })}
              noneLabel={t("organization.advice.unassigned")}
              options={[{ value: NOT_NEEDED, label: t("organization.advice.notNeeded") }, ...units]}
            />
            {a.types.length > 0 && (
              <span className="text-[12.5px] text-muted">
                {t("organization.advice.types", { names: a.types.join(", ") })}
              </span>
            )}
            {a.waiting > 0 && (
              <span className="text-[12.5px] font-medium text-flag">
                {t("organization.advice.waiting", { count: a.waiting })}
              </span>
            )}
          </li>
        ))}
      </ul>
    </SideSheet>
  );
}
