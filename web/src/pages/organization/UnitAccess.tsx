import { lazy, Suspense, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { orgApi, type OrgUnitNode } from "../../api";
import { adminApi } from "../../api/adminApi";
import { programsApi } from "../../api/programsApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Choice, useLabels } from "../programs/Fields";
import { Dialog } from "../../components/work-ui";

const AccountEditor = lazy(() => import("../admin/Admin").then((m) => ({ default: m.AccountEditor })));

export function UnitAccess({ unit, parents }: { unit: OrgUnitNode; parents: string[] }) {
  const l = useLabels();
  const t = useT();
  const people = useQuery({ queryKey: ["org", "members", unit.id], queryFn: () => orgApi.members(unit.id) });
  const groups = useQuery({ queryKey: ["admin-groups"], queryFn: adminApi.groups });
  const settings = useQuery({ queryKey: ["areas", "settings"], queryFn: programsApi.settings });
  const [editing, edit] = useState<{ person?: string; group?: string }>();
  const [area, select] = useState("");
  const assigned = people.data?.items ?? [];
  const items =
    unit.manager_id && unit.manager_name && !assigned.some((m) => m.member_id === unit.manager_id)
      ? [{ member_id: unit.manager_id, name: unit.manager_name, role: "manager" as const }, ...assigned]
      : assigned;
  const members = new Set(items.map((m) => m.member_id));
  const linked =
    settings.data?.programs.filter(
      (a) => !a.archived && (a.unit === unit.id || (a.descendants && parents.includes(a.unit))),
    ) ?? [];
  const candidates = settings.data?.programs.filter((a) => !a.archived && !a.unit) ?? [];
  const relevant =
    groups.data?.items.filter(
      (g) =>
        g.members.some((m) => members.has(m.id)) || linked.some((a) => a.assignments.some((x) => x.group === g.id)),
    ) ?? [];
  const close = () => edit(undefined);
  return (
    <div className="grid min-w-0 gap-4 border-t border-hair pt-4 sm:grid-cols-2">
      <section className="grid min-w-0 content-start gap-2">
        <h3 className="m-0 text-base font-semibold">{l("unitAccess")}</h3>
        <p className="m-0 text-sm text-muted">{l("groupHelp")}</p>
        <ErrorNote error={people.error ?? groups.error} />
        {people.isPending ? (
          <Loading />
        ) : (
          items.length === 0 && <span className="text-sm text-muted">{t("budget.org.noPeople")}</span>
        )}
        <div className="grid max-h-56 overflow-y-auto">
          {items.map((m) => (
            <button
              type="button"
              className="flex min-h-11 flex-wrap items-center justify-between gap-2 rounded-md p-2 text-left text-sm hover:bg-sel"
              onClick={() => edit({ person: m.member_id })}
              key={m.member_id}
            >
              <strong className="text-accent">{m.name}</strong>
              <span className="text-muted">{t(`budget.org.role.${m.role}`)}</span>
            </button>
          ))}
        </div>
        {!!relevant.length && (
          <div className="flex flex-wrap gap-1">
            {relevant.map((g) => (
              <button type="button" key={g.id} className="btn min-h-11" onClick={() => edit({ group: g.id })}>
                {g.name}
              </button>
            ))}
          </div>
        )}
        {!!groups.data?.items.length && (
          <Choice
            label="organizationGroups"
            items={groups.data.items}
            value=""
            set={(group) => group && edit({ group })}
          />
        )}
      </section>
      <section className="grid min-w-0 content-start gap-3">
        <h3 className="m-0 text-base font-semibold">{l("unitPrograms")}</h3>
        <ErrorNote error={settings.error} />
        {linked.map((a) => (
          <Link
            className="rounded-lg border border-hair p-3 text-sm hover:bg-sel"
            key={a.id}
            to="/settings/programs"
            search={{ id: a.id }}
          >
            <strong className="text-accent">{a.name}</strong>
            {a.descendants && (
              <span className="block text-xs text-muted">
                {settings.data?.units.find((u) => u.id === a.unit)?.name} · {l("includeChildren")}
              </span>
            )}
          </Link>
        ))}
        <Link className="btn min-h-11 justify-self-start" to="/settings/programs" search={{ unit: unit.id }}>
          {l("createForUnit")}
        </Link>
        {candidates.length > 0 && <Choice label="linkProgram" items={candidates} value={area} set={select} />}
        {candidates.some((a) => a.id === area) && (
          <Link
            className="btn btn-primary min-h-11 justify-self-start"
            to="/settings/programs"
            search={{ unit: unit.id, id: area }}
          >
            {l("reviewLink")}
          </Link>
        )}
      </section>
      {editing && (
        <Dialog
          wide
          title={editing.person ? t("settings.admin.personDetail") : t("settings.admin.groupDetail")}
          onClose={close}
        >
          <Suspense fallback={<Loading />}>
            <AccountEditor {...editing} onClose={close} />
          </Suspense>
        </Dialog>
      )}
    </div>
  );
}
