import { useState } from "react";
import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { call } from "../../api";
import { modulesApi, type ModuleKey } from "../../modules";
import { useT } from "../../i18n/react";
import { ErrorNote } from "../../ui";

type Profile = { group_id: string; modules: ModuleKey[]; revision: string };
const endpoint = "/tenant/navigation";
const key = ["admin", "group-navigation"];

export function useNavigationProfiles() {
  return useQuery({
    queryKey: key,
    queryFn: () => call<{ items: Profile[] }>("GET", endpoint),
  });
}

export function GroupNavigation({ group }: { group: string }) {
  const t = useT();
  const client = useQueryClient();
  const profiles = useNavigationProfiles();
  const modules = useQuery({ queryKey: ["tenant-modules"], queryFn: modulesApi.list });
  const stored = profiles.data?.items.find((p) => p.group_id === group);
  const [draft, setDraft] = useState<Profile>();
  const current = draft ?? stored ?? { group_id: group, revision: "", modules: [] };
  const save = useMutation({
    mutationFn: (profile: Profile) => call<Profile>("PUT", endpoint, profile),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: key });
      setDraft(undefined);
    },
  });
  const selected = current.modules;
  return (
    <section className="grid gap-2 border-y border-hair py-4" data-testid="group-navigation">
      <strong>{t("adozione.navigation")}</strong>
      <p className="m-0 text-muted">{t("adozione.navHelp")}</p>
      <ErrorNote error={profiles.error ?? modules.error ?? save.error} />
      {profiles.data && modules.data && (
        <>
          <fieldset
            className="m-0 grid min-w-0 grid-cols-1 gap-x-2 border-0 p-0 sm:grid-cols-2"
            disabled={save.isPending}
          >
            <legend className="font-semibold">
              {t(selected.length ? "adozione.navCustom" : "adozione.navDefault")}
            </legend>
            {modules.data.items
              .filter((m) => m.enabled || selected.includes(m.key))
              .map((m) => (
                <label key={m.key} className="flex min-h-11 items-center gap-2">
                  <input
                    type="checkbox"
                    checked={selected.includes(m.key)}
                    onChange={(ev) => {
                      save.reset();
                      setDraft({
                        ...current,
                        modules: ev.target.checked ? [...selected, m.key] : selected.filter((k) => k !== m.key),
                      });
                    }}
                  />
                  <span>
                    {m.name}
                    {!m.enabled && " · " + t("configurazione.modules.off")}
                  </span>
                </label>
              ))}
          </fieldset>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn"
              disabled={!draft || save.isPending}
              onClick={() => save.mutate(current)}
            >
              {t("adozione.navSave")}
            </button>
            {!!selected.length && (
              <button
                type="button"
                className="btn btn-quiet"
                disabled={save.isPending}
                onClick={() => {
                  save.reset();
                  setDraft({ ...current, modules: [] });
                }}
              >
                {t("adozione.navReset")}
              </button>
            )}
            {draft && (
              <button
                type="button"
                className="btn btn-quiet"
                onClick={() => {
                  save.reset();
                  setDraft(undefined);
                }}
                disabled={save.isPending}
              >
                {t("configurazione.common.annulla")}
              </button>
            )}
          </div>
          {save.isSuccess && <span role="status">{t("adozione.saved")}</span>}
        </>
      )}
    </section>
  );
}
