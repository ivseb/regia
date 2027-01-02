import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { adminApi, idpApi, type IdPGroup } from "../../api/adminApi";
import { useT } from "../../i18n/react";
import { Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";

const minus = (a: string[], b: string[]) => a.filter((v) => !b.includes(v));

export function AdminGroupPreview({ mappings }: { mappings: IdPGroup[] }) {
  const t = useT();
  const [person, setPerson] = useState("");
  const [term, setTerm] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [applied, setApplied] = useState(false);
  const groups = useQuery({ queryKey: ["admin-groups"], queryFn: adminApi.groups });
  const roles = useQuery({ queryKey: ["admin-roles"], queryFn: adminApi.roles });
  const people = useQuery({ queryKey: ["admin-members", term], queryFn: () => adminApi.members({ q: term }) });
  const check = useQuery({
    queryKey: ["idp-group-preview", person, applied && from, applied && to],
    queryFn: () => idpApi.preview(person, applied ? from : "", applied ? to : ""),
    enabled: !!person,
    gcTime: 0,
    retry: false,
  });
  const options = [
    ...mappings
      .filter((m) => m.mappings.length)
      .map((m) => ({
        id: `idp:${m.id}`,
        label: `${m.display_name || m.external_id} → ${m.mappings.map((v) => v.group_name).join(", ")}`,
      })),
    ...(groups.data?.items ?? [])
      .filter((g) => !g.system && !g.idp_managed)
      .map((g) => ({
        id: `local:${g.id}`,
        label: `${t("identity.sim.hypothesis")} → ${g.name}`,
      })),
  ];
  const current = check.data?.before.memberships ?? [];
  const permissions = new Map((roles.data?.permissions ?? []).map((p) => [p.key, p.name]));
  const show = (xs: string[]) => (xs.length ? xs.map((key) => permissions.get(key) ?? key).join(" · ") : "—");
  const reset = () => {
    setFrom("");
    setTo("");
    setApplied(false);
  };
  const b = check.data?.before,
    a = check.data?.after;
  return (
    <section className="flex flex-col gap-2 border-b border-hair pb-4" data-testid="idp-preview">
      <SectionTitle>{t("identity.sim.title")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("identity.sim.intro")}</p>
      <div className="grid gap-3 md:grid-cols-2">
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("identity.sim.filter")}</span>
          <input
            type="search"
            className="field"
            autoComplete="off"
            value={term}
            onChange={(e) => {
              setTerm(e.target.value);
              setPerson("");
              reset();
            }}
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("identity.sim.member")}</span>
          <Select
            className="field min-w-0"
            value={person}
            onChange={(e) => {
              setPerson(e.target.value);
              reset();
            }}
          >
            <option value="">{t("identity.sim.choose")}</option>
            {people.data?.items
              .filter((m) => m.member_type !== "supplier" && m.status === "active" && m.has_account)
              .map((m) => (
                <option key={m.id} value={m.id}>
                  {m.display_name} · {m.email}
                </option>
              ))}
          </Select>
        </label>
        {person &&
          (["from", "to"] as const).map((side) => (
            <label key={side} className="flex min-w-0 flex-col gap-1">
              <span className="label">{t(`identity.sim.${side}`)}</span>
              <Select
                className="field min-w-0"
                disabled={check.isFetching}
                value={side === "from" ? from : to}
                onChange={(e) => {
                  (side === "from" ? setFrom : setTo)(e.target.value);
                  setApplied(false);
                }}
              >
                <option value="">{t("identity.sim.skip")}</option>
                {options
                  .filter((opt) => current.includes(opt.id) === (side === "from"))
                  .map((opt) => (
                    <option key={opt.id} value={opt.id}>
                      {opt.label}
                    </option>
                  ))}
              </Select>
            </label>
          ))}
      </div>
      {person && (
        <button
          className="btn btn-primary self-start"
          type="button"
          disabled={(!from && !to) || check.isFetching}
          onClick={() => {
            if (applied) void check.refetch();
            else setApplied(true);
          }}
        >
          {t("identity.sim.check")}
        </button>
      )}
      <ErrorNote error={people.error ?? roles.error ?? groups.error ?? check.error} />
      {check.isFetching && <Loading />}
      {applied && !check.error && !check.isFetching && b && a && (
        <div
          className="border-l-2 border-accent pl-3 text-[13px] [overflow-wrap:anywhere]"
          data-testid="idp-preview-results"
        >
          <strong>{t("identity.sim.unchanged")}</strong>
          {check.data?.no_admin && <p className="font-semibold text-danger">{t("identity.sim.noAdmin")}</p>}
          <dl className="mb-1 grid gap-2">
            {(
              [
                ["added", minus(a.permissions, b.permissions)],
                ["lost", minus(b.permissions, a.permissions)],
                ["addedSources", minus(a.sources, b.sources)],
                ["lostSources", minus(b.sources, a.sources)],
                ["remaining", a.sources.filter((v) => b.sources.includes(v))],
                ["beforeRoles", b.object_roles],
                ["afterRoles", a.object_roles],
              ] as const
            ).map(([label, values]) => (
              <div key={label}>
                <dt className="font-semibold">{t(`identity.sim.${label}`)}</dt>
                <dd className="m-0">{show(values)}</dd>
              </div>
            ))}
          </dl>
        </div>
      )}
    </section>
  );
}
