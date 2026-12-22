import { Select } from "../../components/select";
import { useState } from "react";
import { Recovery, RecoveryHistory } from "./CVERecovery";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../../api";
import { adminApi } from "../../api/adminApi";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { cveChoices, type CVEFeature } from "../../modules";
import { useMe } from "../../shell";

type Profile = { features?: CVEFeature[]; scope: "off" | "group" | "all"; group_id: string };
type Gap = { id: string; started_at: string; resumed_at: string | null };
type Info = { profile: Profile; open: number; unowned: number; services: number; gaps: Gap[] };
const url = "/tenant/cve-profile";

export function FlowHealth() {
  const t = useT();
  const qc = useQueryClient();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  const [draft, setDraft] = useState<Profile>();
  const q = useQuery({ queryKey: ["cve-profile"], queryFn: () => call<Info>("GET", url), enabled: admin });
  const selected = draft ?? q.data?.profile;
  const groups = useQuery({
    queryKey: ["admin", "cve-groups"],
    queryFn: adminApi.groups,
    enabled: admin && selected?.scope === "group",
  });
  const save = useMutation({
    mutationFn: (profile: Profile) => call<Profile>("PUT", url, profile),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["cve-profile"] });
      setDraft(undefined);
    },
  });
  if (!admin || !q.data || !selected) return <ErrorNote error={q.error} />;
  return (
    <section className="flex flex-col gap-3 border border-hair p-4" data-testid="cve-profile">
      <SectionTitle>{t("adoption.reception")}</SectionTitle>
      <div>{t("adoption.impact", { services: q.data.services, open: q.data.open, unowned: q.data.unowned })}</div>
      {q.data.gaps.map((gap) => (
        <Recovery key={gap.id} gap={gap} />
      ))}
      <RecoveryHistory />
      <details>
        <summary className="cursor-pointer font-semibold">
          {t("adoption.pilot")} ·{" "}
          {t(selected.scope === "off" ? "adoption.off" : selected.scope === "all" ? "adoption.all" : "adoption.group")}
        </summary>
        <div className="mt-3 grid gap-3">
          <p className="m-0">{t("adoption.intro")}</p>
          <div className="flex flex-wrap items-end gap-3">
            <label className="flex min-w-0 flex-col gap-1">
              {t("adoption.scope")}
              <Select
                className="field"
                disabled={save.isPending}
                value={selected.scope}
                onChange={(e) => {
                  setDraft({ ...selected, scope: e.target.value as Profile["scope"], group_id: "" });
                  save.reset();
                }}
              >
                <option value="off">{t("adoption.off")}</option>
                <option value="group">{t("adoption.group")}</option>
                <option value="all">{t("adoption.all")}</option>
              </Select>
            </label>
            {selected.scope === "group" && (
              <label className="flex min-w-0 flex-col gap-1">
                {t("adoption.group")}
                <Select
                  className="field"
                  disabled={save.isPending}
                  value={selected.group_id}
                  onChange={(e) => setDraft({ ...selected, group_id: e.target.value })}
                >
                  <option value="">{t("adoption.choose")}</option>
                  {(groups.data?.items ?? [])
                    .filter((g) => !g.system)
                    .map((g) => (
                      <option key={g.id} value={g.id}>
                        {g.name}
                      </option>
                    ))}
                </Select>
              </label>
            )}
          </div>
          {selected.scope !== "off" && (
            <fieldset className="m-0 min-w-0 border-0 p-0" data-testid="profile-features">
              <legend className="font-semibold">{t("adoption.chooseFeatures")}</legend>
              <p className="my-1 text-[13px] text-muted">{t("adoption.featureExplanation")}</p>
              <div className="grid gap-x-4 sm:grid-cols-2 lg:grid-cols-3">
                {cveChoices.map((key) => {
                  const chosen = selected.features ?? ["inventory"];
                  return (
                    <label key={key} className="flex min-h-11 items-center gap-2">
                      <input
                        type="checkbox"
                        checked={chosen.includes(key)}
                        disabled={save.isPending}
                        data-testid={"feature-" + key}
                        onChange={(e) => {
                          const next = new Set(chosen);
                          if (e.target.checked) {
                            next.add(key);
                            if (key === "cab") next.add("changes");
                          } else {
                            next.delete(key);
                            if (key === "changes") next.delete("cab");
                          }
                          setDraft({ ...selected, features: [...next] });
                          save.reset();
                        }}
                      />
                      {t(`adoption.feature.${key}`)}
                    </label>
                  );
                })}
              </div>
            </fieldset>
          )}
          <button
            className="btn self-start"
            disabled={!draft || save.isPending || (selected.scope === "group" && !selected.group_id)}
            onClick={() => save.mutate(selected)}
          >
            {t("adoption.apply")}
          </button>
          {!draft && save.isSuccess && (
            <span role="status" className="text-ok">
              {t("adoption.saved")}
            </span>
          )}
          <ErrorNote error={save.error ?? groups.error} />
        </div>
      </details>
    </section>
  );
}
