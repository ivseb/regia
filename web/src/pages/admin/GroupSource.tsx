// Da dove arrivano le persone di un gruppo: scelte a mano, da un gruppo aziendale o da un reparto. Una sola provenienza
// per volta: la nuova prende il posto di quella di prima.
import { useId, useState, type ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminApi, idpApi, type AdminGroup } from "../../api/adminApi";
import { MutError } from "../../components/adminUi";
import { useT } from "../../i18n/react";
import { GroupCorporate } from "./GroupCorporate";
import { GroupUnit } from "./GroupUnit";
import { invalidateAll } from "./panel";

const SOURCES = ["manual", "corporate", "unit"] as const;
export type GroupSourceKind = (typeof SOURCES)[number];

export function sourceOf(group: AdminGroup): GroupSourceKind {
  if (group.unit) return "unit";
  return group.idp_managed ? "corporate" : "manual";
}

/** children: come si aggiungono le persone a mano, quando la scelta è quella. */
export function GroupSource({ group, children }: { group: AdminGroup; children: ReactNode }) {
  const t = useT();
  const qc = useQueryClient();
  const name = useId();
  const current = sourceOf(group);
  const [chosen, setChosen] = useState<GroupSourceKind>(current);
  const release = useMutation({
    mutationFn: async () => {
      if (group.unit) await adminApi.setGroupUnit(group.id, "", false);
      for (const c of group.corporate) await idpApi.unmap(c.mapping_id);
    },
    onSuccess: () => {
      setChosen("manual");
      invalidateAll(qc);
    },
  });
  return (
    <div className="flex flex-col gap-2">
      <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
        <legend className="sr-only">{t("organization.source.legend")}</legend>
        {SOURCES.map((s) => (
          <label key={s} className="flex min-h-9 items-center gap-2 max-md:min-h-11">
            <input
              type="radio"
              name={name}
              checked={chosen === s}
              disabled={release.isPending}
              onChange={() => (s === "manual" && current !== "manual" ? release.mutate() : setChosen(s))}
            />
            {t(`organization.source.${s}`)}
          </label>
        ))}
      </fieldset>
      {chosen !== "manual" && (
        <div className="flex flex-col gap-2 border-l-2 border-accent pl-3">
          {chosen === "corporate" ? <GroupCorporate group={group} /> : <GroupUnit group={group} />}
          {chosen === current && (
            <div className="flex flex-col gap-1">
              <button
                type="button"
                className="btn self-start py-1.5"
                disabled={release.isPending}
                onClick={() => release.mutate()}
              >
                {t("organization.source.unlink")}
              </button>
              <span className="text-[12.5px] text-muted">{t("organization.source.unlinkHelp")}</span>
            </div>
          )}
        </div>
      )}
      {chosen === "manual" && current === "manual" && children}
      <MutError errors={[release.error]} />
    </div>
  );
}
