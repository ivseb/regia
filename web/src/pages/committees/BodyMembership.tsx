import { useT } from "../../i18n/react";
import type { Dispatch, SetStateAction } from "react";
import type { Member } from "../../api/requestTypes";

type Votes = Record<string, boolean>;
type MembershipProps = {
  list: Member[];
  chair: string;
  members: Votes;
  setMembers: Dispatch<SetStateAction<Votes>>;
  catalog: { groups: { id: string; name: string; members: number }[] } | undefined;
  groups: Votes;
  setGroups: Dispatch<SetStateAction<Votes>>;
};

export function BodyMembership({ list, chair, members, setMembers, catalog, groups, setGroups }: MembershipProps) {
  const t = useT();
  return (
    <>
      <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
        <legend className="label pb-1">{t("work.governance.members")}</legend>
        <div className="grid grid-cols-1 gap-x-6 sm:grid-cols-2 lg:grid-cols-3">
          {list.map((m) => {
            const on = m.id in members || m.id === chair;
            return (
              <div key={m.id} className="flex items-center gap-2 border-b border-hair py-1">
                <label className="flex flex-1 items-center gap-2">
                  <input
                    type="checkbox"
                    checked={on}
                    disabled={m.id === chair}
                    onChange={(e) =>
                      setMembers((s) => {
                        const n = { ...s };
                        if (e.target.checked) n[m.id] = true;
                        else delete n[m.id];
                        return n;
                      })
                    }
                  />
                  {m.display_name}
                </label>
                {on && (
                  <label className="flex items-center gap-1 text-[12px] text-muted">
                    <input
                      type="checkbox"
                      checked={m.id === chair || members[m.id] !== false}
                      disabled={m.id === chair}
                      onChange={(e) => setMembers((s) => ({ ...s, [m.id]: e.target.checked }))}
                    />
                    {t("work.governance.body.votes")}
                  </label>
                )}
              </div>
            );
          })}
        </div>
      </fieldset>
      {(catalog?.groups.length ?? 0) > 0 && (
        <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
          <legend className="label pb-1">{t("work.governance.body.groups")}</legend>
          <p className="m-0 pb-1 text-[12.5px] text-muted">{t("work.governance.body.groupsHint")}</p>
          <div className="grid grid-cols-1 gap-x-6 sm:grid-cols-2 lg:grid-cols-3">
            {catalog?.groups.map((g) => {
              const on = g.id in groups;
              return (
                <div key={g.id} className="flex items-center gap-2 border-b border-hair py-1">
                  <label className="flex flex-1 items-center gap-2">
                    <input
                      type="checkbox"
                      checked={on}
                      onChange={(e) =>
                        setGroups((s) => {
                          const n = { ...s };
                          if (e.target.checked) n[g.id] = true;
                          else delete n[g.id];
                          return n;
                        })
                      }
                    />
                    <span>
                      {g.name} <span className="text-[12px] text-muted">({g.members})</span>
                    </span>
                  </label>
                  {on && (
                    <label className="flex items-center gap-1 text-[12px] text-muted">
                      <input
                        type="checkbox"
                        checked={groups[g.id] !== false}
                        onChange={(e) => setGroups((s) => ({ ...s, [g.id]: e.target.checked }))}
                      />
                      {t("work.governance.body.groupVote")}
                    </label>
                  )}
                </div>
              );
            })}
          </div>
        </fieldset>
      )}
    </>
  );
}
