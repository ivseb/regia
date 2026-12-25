// La scheda di un gruppo: che cosa può fare chi ne fa parte, poi chi c'è e da dove arriva.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminApi, type AdminGroup } from "../../api/adminApi";
import { ConfirmButton, KV, MutError } from "../../components/adminUi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { GroupPeople } from "./GroupPeople";
import { GroupRoles } from "./GroupRoles";
import { invalidateAll } from "./panel";

export function GroupForm({
  group,
  onSaved,
  onCancel,
}: {
  group?: AdminGroup;
  onSaved: (id: string) => void;
  onCancel?: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [name, setName] = useState(group?.name ?? "");
  const save = useMutation({
    mutationFn: async () => {
      const body = { name };
      if (group) {
        await adminApi.updateGroup(group.id, body);
        return group.id;
      }
      return (await adminApi.createGroup(body)).id;
    },
    onSuccess: (id) => {
      invalidateAll(qc);
      onSaved(id);
    },
  });
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      {!group && <SectionTitle>{t("settings.admin.newGroup")}</SectionTitle>}
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("settings.common.nome")}</span>
        <input
          className="field"
          required
          maxLength={120}
          value={name}
          disabled={group?.system}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <ErrorNote error={save.error} />
      {!group?.system && (
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary" disabled={save.isPending || !name.trim()}>
            {group ? t("settings.common.salva") : t("settings.admin.createGroup")}
          </button>
          {onCancel && (
            <button type="button" className="btn" onClick={onCancel}>
              {t("settings.common.annulla")}
            </button>
          )}
        </div>
      )}
    </form>
  );
}

export function GroupPanel({ group, onDeleted }: { group: AdminGroup; onDeleted: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const del = useMutation({
    mutationFn: () => adminApi.deleteGroup(group.id),
    onSuccess: () => {
      invalidateAll(qc);
      onDeleted();
    },
  });
  const u = group.usage;
  const inUse = u.processes.length + u.documents.length + u.elements + u.approvals > 0;
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1">
        <h2 className="m-0 text-[22px] font-bold">{group.name}</h2>
        {group.system && <span className="text-muted">{t("settings.admin.systemGroupIncludes")}</span>}
      </div>
      <GroupRoles group={group} />
      <GroupPeople group={group} />
      {inUse && (
        <section className="flex flex-col">
          <SectionTitle>{t("settings.admin.whereUsed")}</SectionTitle>
          <dl className="m-0">
            {u.processes.length > 0 && <KV label={t("settings.admin.regoleDeiProcessi")}>{u.processes.join(", ")}</KV>}
            {u.documents.length > 0 && <KV label={t("settings.admin.documentsOf")}>{u.documents.join(", ")}</KV>}
            {u.elements > 0 && (
              <KV label={t("settings.admin.elementRoles")}>{t("settings.admin.itemCount", { count: u.elements })}</KV>
            )}
            {u.approvals > 0 && <KV label={t("settings.admin.approvalsInProgress")}>{u.approvals}</KV>}
          </dl>
        </section>
      )}
      {!group.system && <GroupForm key={group.name} group={group} onSaved={() => undefined} />}
      {u.processes.length > 0 && (
        <p className="m-0 border-l-2 border-flag pl-3 text-[12.5px]">{t("settings.admin.leRegoleDeiProcessi")}</p>
      )}
      <MutError errors={[del.error]} />
      {!group.system && (
        <div>
          <ConfirmButton
            label={t("settings.admin.deleteGroup")}
            confirm={t("settings.common.elimina")}
            danger
            disabled={inUse}
            title={inUse ? t("settings.admin.groupIsIn") : undefined}
            pending={del.isPending}
            onConfirm={() => del.mutate()}
          />
        </div>
      )}
    </div>
  );
}
