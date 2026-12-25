// La scheda di un gruppo: chi ci sta, da dove arriva e che cosa può fare.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { adminApi, type AdminGroup } from "../../api/adminApi";
import { ConfirmButton, KV, MutError } from "../../components/adminUi";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { GroupSource } from "./GroupSource";
import { STATUS_LABELS } from "./memberLabels";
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
  const roles = useQuery({ queryKey: ["admin-roles"], queryFn: adminApi.roles });
  const [who, setWho] = useState("");
  const [roleID, setRoleID] = useState("");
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
  const assign = useMutation({
    mutationFn: () => adminApi.assign(roleID, { group_id: group.id }),
    onSuccess: () => {
      setRoleID("");
      invalidateAll(qc);
    },
  });
  const unassign = useMutation({ mutationFn: adminApi.unassign, onSuccess: () => invalidateAll(qc) });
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
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h2 className="m-0 text-[22px] font-bold">{group.name}</h2>
        {group.system && <span className="text-muted">{t("settings.admin.systemGroupIncludes")}</span>}
      </div>
      <section className="flex flex-col gap-2">
        <SectionTitle
          aside={<span className="font-mono text-[11.5px] text-muted tabular">{group.members.length}</span>}
        >
          {t("settings.admin.membri")}
        </SectionTitle>
        {!group.system && (
          <GroupSource key={String(group.idp_managed)} group={group}>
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
        <ul className="m-0 flex max-h-[360px] list-none flex-col overflow-y-auto p-0">
          {group.members.map((m) => (
            <li key={m.id} className="flex items-center gap-2 border-b border-hair py-1.5">
              <span className="flex-1">
                {m.name}
                {m.status && m.status !== "active" && (
                  <span className="text-muted"> · {STATUS_LABELS[m.status] ?? m.status}</span>
                )}
              </span>
              {!group.system && !group.idp_managed && (
                <button
                  type="button"
                  className="text-[12px] text-muted underline hover:text-danger"
                  onClick={() => remove.mutate(m.id)}
                >
                  {t("settings.common.drop2")}
                </button>
              )}
            </li>
          ))}
        </ul>
      </section>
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

      <section className="flex flex-col gap-2">
        <SectionTitle>{t("settings.admin.groupRoles")}</SectionTitle>
        <ul className="m-0 flex list-none flex-col p-0">
          {group.roles.map((r) => (
            <li key={r.assignment_id} className="flex items-center gap-2 border-b border-hair py-1.5">
              <span className="flex-1">{r.name}</span>
              <button
                type="button"
                className="text-[12px] text-muted underline hover:text-danger"
                onClick={() => unassign.mutate(r.assignment_id)}
              >
                {t("settings.common.drop2")}
              </button>
            </li>
          ))}
          {group.roles.length === 0 && <li className="py-1.5 text-muted">{t("settings.admin.nessuno")}</li>}
        </ul>
        <form
          className="flex flex-wrap gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (roleID) assign.mutate();
          }}
        >
          <Select
            className="field min-w-0 flex-1"
            aria-label={t("settings.common.ruolo")}
            value={roleID}
            onChange={(e) => setRoleID(e.target.value)}
          >
            <option value="">{t("settings.admin.fromARoleTo")}</option>
            {(roles.data?.items ?? [])
              .filter((r) => r.scopes.includes("org") && !group.roles.some((x) => x.id === r.id))
              .map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
          </Select>
          <button className="btn py-1.5" disabled={!roleID || assign.isPending}>
            {t("settings.admin.assegna")}
          </button>
        </form>
      </section>
      {!group.system && <GroupForm key={group.name} group={group} onSaved={() => undefined} />}
      {u.processes.length > 0 && (
        <p className="m-0 border-l-2 border-flag pl-3 text-[12.5px]">{t("settings.admin.leRegoleDeiProcessi")}</p>
      )}

      <MutError errors={[add.error, remove.error, assign.error, unassign.error, del.error]} />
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
