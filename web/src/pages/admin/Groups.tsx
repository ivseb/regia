// Persone → Gruppi: l'elenco, con la scheda del gruppo scelto accanto.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { adminApi, type AdminGroup } from "../../api/adminApi";
import { SidePanel, Tag } from "../../components/adminUi";
import { ErrorNote } from "../../components/ui";
import { tr } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { GroupForm, GroupPanel } from "./GroupPanel";
import { NEW, PANEL_WRAP, useScrollOnMobile } from "./panel";

function usageText(u: AdminGroup["usage"]): string[] {
  const out: string[] = [];
  if (u.processes.length) out.push(tr("settings.admin.usageProcesses", { count: u.processes.length }));
  if (u.documents.length) out.push(tr("settings.admin.usageDocuments", { count: u.documents.length }));
  if (u.elements) out.push(tr("settings.admin.usageElements", { count: u.elements }));
  if (u.approvals) out.push(tr("settings.admin.usageApprovals", { count: u.approvals }));
  return out;
}

/** Da dove arrivano le persone, in poche parole. */
function SourceText({ group }: { group: AdminGroup }) {
  const t = useT();
  if (group.unit)
    return (
      <>{t(group.unit.include_sub ? "groups.list.fromUnitSub" : "groups.list.fromUnit", { unit: group.unit.name })}</>
    );
  if (group.corporate.length === 0) return <>{t("groups.list.manual")}</>;
  return (
    <>
      {t("groups.list.fromCorporate", { names: group.corporate.map((c) => c.name).join(", ") })}
      {group.corporate.some((c) => c.waiting) && <span className="text-flag"> {t("groups.list.waiting")}</span>}
    </>
  );
}

export function GroupsTab({ selected, onSelect }: { selected?: string; onSelect: (id?: string) => void }) {
  const t = useT();
  const groups = useQuery({ queryKey: ["admin-groups"], queryFn: adminApi.groups });
  const panel = useScrollOnMobile(selected);
  const items = groups.data?.items ?? [];
  const group = items.find((g) => g.id === selected);
  return (
    <>
      <div className="flex flex-wrap items-center gap-3 border-b border-hair px-4 py-3 md:px-7">
        <p className="m-0 max-w-[620px] flex-[1_1_320px] text-muted">{t("settings.admin.groupsReceive")}</p>
        <Link to="/settings/import" search={{ what: "groups" }} className="btn no-underline">
          {t("groups.list.import")}
        </Link>
        <button className="btn btn-primary" onClick={() => onSelect(NEW)}>
          {t("settings.admin.newGroup")}
        </button>
      </div>
      <div className="flex flex-wrap">
        <div className="min-w-0 flex-[999_1_520px] px-4 md:px-7">
          <ErrorNote error={groups.error} />
          <ul className="m-0 flex list-none flex-col p-0">
            {items.map((g) => {
              const used = usageText(g.usage);
              return (
                <li key={g.id} className={`border-b border-hair py-2.5 ${selected === g.id ? "bg-sel" : ""}`}>
                  <button
                    className="flex w-full flex-wrap items-baseline gap-x-2 text-left"
                    aria-current={selected === g.id ? "true" : undefined}
                    onClick={() => onSelect(g.id)}
                  >
                    <span className="font-medium hover:underline">{g.name}</span>
                    {g.system && <Tag>{t("settings.common.system")}</Tag>}
                    <span className="ml-auto font-mono text-[11.5px] text-muted tabular">
                      {g.members.length > 0 ? (
                        t("settings.admin.memberCount", { count: g.members.length })
                      ) : (
                        <span className="text-flag">{t("organization.people.emptyGroup")}</span>
                      )}
                    </span>
                  </button>
                  <span className="block text-[12.5px]">
                    {g.roles.length > 0 ? (
                      t("settings.admin.rolesList", { list: g.roles.map((r) => r.name).join(", ") })
                    ) : (
                      <span className={g.system ? "text-muted" : "text-flag"}>{t("groups.list.noRoles")}</span>
                    )}
                  </span>
                  {(!g.system || used.length > 0) && (
                    <span className="block text-[12px] text-muted">
                      {!g.system && <SourceText group={g} />}
                      {!g.system && used.length > 0 && " · "}
                      {used.length > 0 && <>{t("settings.admin.usedInList", { list: used.join(", ") })}</>}
                    </span>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
        {selected && groups.data && (
          <div ref={panel} className={`${PANEL_WRAP} flex-[1_1_420px]`}>
            <SidePanel label={t("settings.admin.groupDetail")} onClose={() => onSelect(undefined)}>
              {selected === NEW ? (
                <GroupForm onSaved={(id) => onSelect(id)} onCancel={() => onSelect(undefined)} />
              ) : group ? (
                <GroupPanel key={group.id} group={group} onDeleted={() => onSelect(undefined)} />
              ) : (
                <p className="text-muted">{t("settings.admin.groupNonexistent")}</p>
              )}
            </SidePanel>
          </div>
        )}
      </div>
    </>
  );
}
