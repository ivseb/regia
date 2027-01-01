// Le persone del gruppo, con la scelta di da dove arrivano. Solo quelle scelte a mano si aggiungono e si tolgono qui.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminApi, type AdminGroup } from "../../api/adminApi";
import { MutError } from "../../components/adminUi";
import { ConfirmStep } from "../../components/ConfirmStep";
import { EntitySelect } from "../../components/select";
import { SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { GroupSource, sourceOf } from "./GroupSource";
import { STATUS_LABELS } from "./memberLabels";
import { invalidateAll } from "./panel";
import { leaveGroupEffects } from "./roleEffects";

export function GroupPeople({ group }: { group: AdminGroup }) {
  const t = useT();
  const qc = useQueryClient();
  const [who, setWho] = useState("");
  const add = useMutation({
    mutationFn: () => adminApi.addToGroup(group.id, who),
    onSuccess: () => {
      setWho("");
      invalidateAll(qc);
    },
  });
  const remove = useMutation({
    mutationFn: (m: string) => adminApi.removeFromGroup(group.id, m),
    onSuccess: () => invalidateAll(qc),
  });
  const title = t(group.system ? "settings.admin.membri" : "organization.source.legend");
  const source = sourceOf(group);
  return (
    <section className="flex flex-col gap-2" aria-label={title}>
      <SectionTitle>{title}</SectionTitle>
      {!group.system && (
        <GroupSource key={source} group={group}>
          <form
            className="flex flex-wrap gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (who) add.mutate();
            }}
          >
            <EntitySelect
              kind="member"
              className="field min-w-0 flex-1"
              aria-label={t("settings.common.persona")}
              noneLabel={t("settings.admin.addAPerson")}
              filter={(o) => !group.members.some((x) => x.id === o.value)}
              value={who}
              onChange={setWho}
            />
            <button className="btn py-1.5" disabled={!who || add.isPending}>
              {t("settings.common.add")}
            </button>
          </form>
        </GroupSource>
      )}
      {group.members.length > 0 && (
        <>
          <span className="label pt-1">{t("groups.people.now", { count: group.members.length })}</span>
          <ul className="m-0 flex max-h-[360px] list-none flex-col overflow-y-auto p-0">
            {group.members.map((m) => (
              <li key={m.id} className="flex flex-wrap items-center gap-2 border-b border-hair py-1.5">
                <span className="flex-1">
                  {m.name}
                  {m.status && m.status !== "active" && (
                    <span className="text-muted"> · {STATUS_LABELS[m.status] ?? m.status}</span>
                  )}
                </span>
                {!group.system && source === "manual" && (
                  <ConfirmStep
                    link
                    danger
                    className="text-[12px]"
                    label={t("settings.common.drop2")}
                    question={t("settings.roleEffects.leaveQuestion", { name: m.name, group: group.name })}
                    confirmLabel={t("settings.roleEffects.confirm")}
                    effects={leaveGroupEffects(group, m.name)}
                    onConfirm={() => remove.mutate(m.id)}
                    testId="gruppo-togli"
                  />
                )}
              </li>
            ))}
          </ul>
        </>
      )}
      <MutError errors={[add.error, remove.error]} />
    </section>
  );
}
