import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { IdPGroup } from "../../api/adminApi";
import { identityRulesApi, type RuleScope } from "../../api/identityRulesApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { Select } from "../../components/select";
import { ConfirmButton } from "../../components/adminUi";
import { useT } from "../../i18n/react";

// Regole «gruppo dell'IdP ⇒ ruolo sull'unità principale o sull'organizzazione», con l'effetto
// mostrato prima di salvare. Gli incarichi che ne nascono si cambiano solo dall'IdP.
export function RulesSection({ groups }: { groups: IdPGroup[] }) {
  const t = useT();
  const qc = useQueryClient();
  const data = useQuery({ queryKey: ["admin-idp-rules"], queryFn: identityRulesApi.rules });
  const refresh = () => {
    for (const k of ["admin-idp-rules", "admin-members", "admin-member", "assignments"])
      qc.invalidateQueries({ queryKey: [k] });
  };
  const remove = useMutation({ mutationFn: (id: string) => identityRulesApi.remove(id), onSuccess: refresh });
  const rules = data.data?.items ?? [];
  if (!data.isSuccess && !data.error) return null;
  if (data.isSuccess && !rules.length && !groups.length) return null;
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>{t("identity.rules.title")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("identity.rules.intro")}</p>
      <ErrorNote error={data.error} />
      <ul className="m-0 flex list-none flex-col p-0" aria-label={t("identity.rules.title")}>
        {rules.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-hair py-2">
            <span>
              {t("identity.rules.sentence", {
                group: r.idp_group_name,
                role: r.role_name,
                scope: t(`identity.rules.scope.${r.scope}`),
              })}
            </span>
            <ConfirmButton
              label={t("identity.rules.delete")}
              confirm={t("identity.rules.deleteHelp")}
              pending={remove.isPending}
              danger
              onConfirm={() => remove.mutate(r.id)}
            />
          </li>
        ))}
      </ul>
      <ErrorNote error={remove.error} />
      {groups.length > 0 && <NewRule groups={groups} roles={data.data?.roles ?? []} onSaved={refresh} />}
    </section>
  );
}

function NewRule({
  groups,
  roles,
  onSaved,
}: {
  groups: IdPGroup[];
  roles: { id: string; name: string; scopes: string[] }[];
  onSaved: () => void;
}) {
  const t = useT();
  const [group, setGroup] = useState("");
  const [role, setRole] = useState("");
  const [scope, setScope] = useState<RuleScope>("primary_unit");
  const [confirm, setConfirm] = useState(false);
  const input = { idp_group_id: group, role_id: role, scope, confirm_org: scope === "org" && confirm };
  const ready = group !== "" && role !== "";
  const needed = scope === "org" ? "org" : "unit";
  const preview = useMutation({ mutationFn: () => identityRulesApi.preview(input) });
  const save = useMutation({
    mutationFn: () => identityRulesApi.create(input),
    onSuccess: () => {
      setGroup("");
      setRole("");
      setConfirm(false);
      preview.reset();
      onSaved();
    },
  });
  const reset = () => {
    preview.reset();
    setConfirm(false);
  };
  const p = preview.data;
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (ready) save.mutate();
      }}
    >
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-48 flex-col gap-1">
          <span className="label">{t("identity.rules.group")}</span>
          <Select
            value={group}
            onChange={(e) => {
              setGroup(e.target.value);
              reset();
            }}
          >
            <option value="">{t("identity.rules.choose")}</option>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.display_name || g.external_id}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-48 flex-col gap-1">
          <span className="label">{t("identity.rules.scope")}</span>
          <Select
            value={scope}
            onChange={(e) => {
              setScope(e.target.value as RuleScope);
              setRole("");
              reset();
            }}
          >
            <option value="primary_unit">{t("identity.rules.scope.primary_unit")}</option>
            <option value="org">{t("identity.rules.scope.org")}</option>
          </Select>
        </label>
        <label className="flex min-w-48 flex-col gap-1">
          <span className="label">{t("identity.rules.role")}</span>
          <Select
            value={role}
            onChange={(e) => {
              setRole(e.target.value);
              reset();
            }}
          >
            <option value="">{t("identity.rules.choose")}</option>
            {roles
              .filter((r) => r.scopes.includes(needed))
              .map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
          </Select>
        </label>
      </div>
      {p && (
        <div className="flex flex-col gap-1 text-[12.5px]" role="status">
          <span className="font-medium">
            {t("identity.rules.previewPeople", { count: p.people })}
            {scope === "primary_unit" && p.units > 0 && " " + t("identity.rules.previewUnits", { count: p.units })}
          </span>
          {p.names.length > 0 && <span>{t("identity.rules.previewNames", { names: p.names.join(", ") })}</span>}
          {p.without_unit > 0 && (
            <span>
              {t("identity.rules.previewWithout", { count: p.without_unit, names: p.without_names.join(", ") })}
            </span>
          )}
          {scope === "org" && p.externals > 0 && (
            <span>{t("identity.rules.previewExternals", { count: p.externals })}</span>
          )}
        </div>
      )}
      {p && scope === "org" && (
        <label className="flex items-start gap-2">
          <input type="checkbox" className="mt-0.5" checked={confirm} onChange={(e) => setConfirm(e.target.checked)} />
          <span>{t("identity.rules.confirmOrg")}</span>
        </label>
      )}
      <ErrorNote error={preview.error ?? save.error} />
      <div className="flex gap-2">
        <button type="button" className="btn" disabled={!ready || preview.isPending} onClick={() => preview.mutate()}>
          {t("identity.rules.preview")}
        </button>
        <button className="btn btn-primary" disabled={!p || save.isPending || (scope === "org" && !confirm)}>
          {t("identity.rules.save")}
        </button>
      </div>
    </form>
  );
}
