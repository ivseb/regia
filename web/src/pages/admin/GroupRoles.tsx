// Che cosa può fare chi è nel gruppo: i ruoli che ha, spiegati, e quelli proposti per i gruppi di partenza. Regia non
// ne dà nessuno da sola: li aggiunge chi amministra, uno per uno.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { adminApi, type AdminGroup } from "../../api/adminApi";
import { MutError, Tag } from "../../components/adminUi";
import { Select } from "../../components/select";
import { SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { invalidateAll } from "./panel";
import { isMachineRole, roleDescription } from "./systemRoles";

export function GroupRoles({ group }: { group: AdminGroup }) {
  const t = useT();
  const qc = useQueryClient();
  const roles = useQuery({ queryKey: ["admin-roles"], queryFn: adminApi.roles });
  const [picking, setPicking] = useState(false);
  const [picked, setPicked] = useState("");
  const all = roles.data?.items ?? [];
  const explain = (id: string) => {
    const role = all.find((r) => r.id === id);
    return role ? roleDescription(role) : "";
  };
  const assign = useMutation({
    mutationFn: (role: string) => adminApi.assign(role, { group_id: group.id }),
    onSuccess: () => {
      setPicked("");
      setPicking(false);
      invalidateAll(qc);
    },
  });
  const unassign = useMutation({ mutationFn: adminApi.unassign, onSuccess: () => invalidateAll(qc) });
  const free = all.filter(
    (r) => r.scopes.includes("org") && !isMachineRole(r) && !group.roles.some((x) => x.id === r.id),
  );
  return (
    <section className="flex flex-col gap-2" aria-label={t("groups.roles.title")}>
      <SectionTitle>{t("groups.roles.title")}</SectionTitle>
      {group.roles.length === 0 && !group.system && (
        <p className="m-0 border-l-2 border-flag pl-3" role="note">
          {t("groups.roles.none")}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {group.roles.map((r) => (
          <li key={r.assignment_id} className="flex items-start gap-3 border-b border-hair py-2">
            <span className="min-w-0 flex-1">
              <span className="font-medium">{r.name}</span>
              <span className="block text-[12.5px] text-muted">{explain(r.id)}</span>
            </span>
            <button
              type="button"
              className="text-[12px] text-muted underline hover:text-danger max-md:min-h-11"
              aria-label={t("groups.roles.remove", { role: r.name })}
              disabled={unassign.isPending}
              onClick={() => unassign.mutate(r.assignment_id)}
            >
              {t("settings.common.drop2")}
            </button>
          </li>
        ))}
        {group.suggested_roles.map((r) => (
          <li key={r.id} className="flex items-start gap-3 border-b border-hair py-2">
            <span className="min-w-0 flex-1">
              <span className="flex flex-wrap items-baseline gap-2">
                <span className="font-medium">{r.name}</span>
                <Tag>{t("groups.roles.suggested")}</Tag>
              </span>
              <span className="block text-[12.5px] text-muted">{explain(r.id)}</span>
            </span>
            <button
              type="button"
              className="btn py-1"
              aria-label={t("groups.roles.addNamed", { role: r.name })}
              disabled={assign.isPending}
              onClick={() => assign.mutate(r.id)}
            >
              {t("settings.common.add")}
            </button>
          </li>
        ))}
      </ul>
      {group.suggested_roles.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted">{t("groups.roles.suggestedHelp")}</p>
      )}
      {picking ? (
        <form
          className="flex flex-col gap-2 border-l-2 border-accent pl-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (picked) assign.mutate(picked);
          }}
        >
          <Select
            className="field"
            aria-label={t("settings.common.ruolo")}
            value={picked}
            onChange={(e) => setPicked(e.target.value)}
          >
            <option value="">{t("groups.roles.choose")}</option>
            {free.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </Select>
          {picked && <p className="m-0 text-[12.5px]">{explain(picked)}</p>}
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary py-1.5" disabled={!picked || assign.isPending}>
              {t("groups.roles.give")}
            </button>
            <button
              type="button"
              className="btn py-1.5"
              onClick={() => {
                setPicking(false);
                setPicked("");
              }}
            >
              {t("settings.common.annulla")}
            </button>
          </div>
        </form>
      ) : (
        <button type="button" className="btn self-start py-1.5" onClick={() => setPicking(true)}>
          {t(group.roles.length + group.suggested_roles.length > 0 ? "groups.roles.other" : "groups.roles.first")}
        </button>
      )}
      <MutError errors={[roles.error, assign.error, unassign.error]} />
    </section>
  );
}
