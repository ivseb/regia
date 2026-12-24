// Scheda della persona: gli incarichi, dove valgono, fino a quando e da dove arrivano, con il modo di cambiarli.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { adminApi, type AccessGrant, type AdminMember } from "../../api/adminApi";
import { fmtDate } from "../../i18n/format";
import { dayText } from "../../api/substitutesApi";
import { useT } from "../../i18n/react";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { Tag } from "../../components/adminUi";
import { InlineExpiry } from "../access/ExpiryControls";
import { AssignDialog } from "../organization/AssignDialog";
import { AdminOrganizationAssignment } from "./AdminOrganizationAssignment";

export function AccessExplainSection({ member }: { member: AdminMember }) {
  const t = useT();
  const id = member.id;
  const queryKey = ["admin-member-access", id];
  const qc = useQueryClient();
  const access = useQuery({ queryKey, queryFn: () => adminApi.memberAccess(id) });
  const roles = useQuery({ queryKey: ["admin-roles"], queryFn: adminApi.roles });
  const [assignScope, setAssignScope] = useState<"tenant" | "unit">();
  const refresh = () => {
    for (const key of ["admin-member-access", "admin-member", "admin-members", "admin-roles"]) {
      void qc.invalidateQueries({ queryKey: [key] });
    }
  };
  const remove = useMutation({ mutationFn: adminApi.unassign, onSuccess: refresh });
  const names = new Map((roles.data?.permissions ?? []).map((p) => [p.key, p.name]));
  const nameOf = (p: string) => (p === "*" ? t("settings.adminAccess.tutto") : (names.get(p) ?? p));
  const grants = access.data?.grants ?? [];
  const permissions = access.data?.permissions ?? [];
  const direct = (g: AccessGrant) => g.scope !== "unit" && g.source === "direct" && g.origin === "manual";
  const canEditOrg = member.status !== "anonymized";
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("settings.adminAccess.title")}</SectionTitle>
      <ErrorNote error={access.error ?? remove.error} />
      {access.isPending && <Loading />}
      {access.data && (
        <>
          {!access.data.enabled && <p className="m-0 text-muted">{t("settings.adminAccess.accountInactive")}</p>}
          {grants.length === 0 && access.data.enabled && (
            <p className="m-0 text-muted">{t("settings.adminAccess.none")}</p>
          )}
          <ul className="m-0 flex list-none flex-col p-0">
            {grants.map((g) => (
              <li
                key={g.assignment_id || `${g.scope_id}:${g.source}:${g.role_id}`}
                className="flex flex-wrap items-start justify-between gap-2 border-b border-hair py-2"
              >
                <div className="grid gap-0.5">
                  <strong>{g.role}</strong>
                  <span className="text-[12.5px]">
                    <GrantScope grant={g} />
                  </span>
                  <span className="text-[12px] text-muted">
                    {t(`settings.adminAccess.source.${g.source}`, { name: g.holder_name })}
                    {g.assignment_id && (
                      <>
                        {" "}
                        · {g.origin === "idp_rule" ? t("identity.origin.idpRule") : t(`assignments.origin.${g.origin}`)}
                      </>
                    )}
                  </span>
                  {g.state !== "active" && (
                    <span>
                      <Tag tone="muted">{t(`settings.adminAccess.state.${g.state}`)}</Tag>
                    </span>
                  )}
                  {g.state === "scheduled" && g.starts_at && (
                    <span className="text-[12px] text-muted">
                      {t("assignments.since", { date: fmtDate(g.starts_at) })}
                    </span>
                  )}
                  {!direct(g) && (
                    <span className="text-[12px] text-muted">
                      {g.last_day
                        ? t("assignments.untilDate", { date: dayText(g.last_day) })
                        : !g.holder_last_day && t("access.expiry.none")}
                    </span>
                  )}
                  {g.holder_last_day && (
                    <span className="text-[12px] text-muted">
                      {t(
                        g.source === "substitute"
                          ? "settings.adminAccess.substituteExpiry"
                          : "settings.adminAccess.holderExpiry",
                        {
                          date: dayText(g.holder_last_day),
                        },
                      )}
                    </span>
                  )}
                  {!direct(g) && <GrantManagement grant={g} />}
                </div>
                {direct(g) && (
                  <div className="grid justify-items-end gap-1">
                    <InlineExpiry at={g.expires_at} assignment={g.assignment_id} />
                    <button
                      type="button"
                      className="text-[12px] underline hover:text-danger"
                      disabled={remove.isPending}
                      onClick={() => remove.mutate(g.assignment_id)}
                    >
                      {t("assignments.revoke")}
                    </button>
                  </div>
                )}
              </li>
            ))}
          </ul>
          {permissions.length > 0 && (
            <details className="text-[12.5px]">
              <summary className="cursor-pointer text-accent">
                {t("settings.adminAccess.effectivePermissions", { count: permissions.length })}
              </summary>
              <ul className="m-0 mt-1 flex list-none flex-col p-0">
                {permissions.map((p) => (
                  <li
                    key={`${p.scope}:${p.scope_id}:${p.include_sub}:${p.permission}`}
                    className="grid border-b border-hair py-1"
                  >
                    <strong>
                      {nameOf(p.permission)} · <GrantScope grant={p} />
                    </strong>
                    <span className="text-[12px] text-muted">
                      {p.from
                        .map((i) => {
                          const grant = grants[i];
                          return `${grant.role} · ${t(`settings.adminAccess.source.${grant.source}`, { name: grant.holder_name })}`;
                        })
                        .join(" / ")}
                    </span>
                  </li>
                ))}
              </ul>
            </details>
          )}
        </>
      )}
      {canEditOrg && (
        <button
          type="button"
          className="btn self-start"
          onClick={() => setAssignScope(member.member_type === "standard" ? "unit" : "tenant")}
        >
          {t("assignments.assign")}
        </button>
      )}
      {assignScope === "tenant" && (
        <AdminOrganizationAssignment
          member={member}
          grants={grants}
          onUnit={member.member_type === "standard" ? () => setAssignScope("unit") : undefined}
          refresh={refresh}
          close={() => setAssignScope(undefined)}
        />
      )}
      {assignScope === "unit" && (
        <AssignDialog
          onOrganization={() => setAssignScope("tenant")}
          member={id}
          admin
          queryKey={queryKey}
          onClose={() => setAssignScope(undefined)}
        />
      )}
    </section>
  );
}

function GrantScope({ grant }: { grant: Pick<AccessGrant, "scope" | "scope_name" | "include_sub"> }) {
  const t = useT();
  if (grant.scope === "tenant") return t("settings.adminAccess.organization");
  if (grant.scope === "space") return t("settings.adminAccess.space", { space: grant.scope_name });
  return t(grant.include_sub ? "settings.adminAccess.unitAndChildren" : "settings.adminAccess.unitOnly", {
    unit: grant.scope_name,
  });
}

function GrantManagement({ grant }: { grant: AccessGrant }) {
  const t = useT();
  const g = grant;
  const cls = "justify-self-start text-[12px] text-accent underline";
  if (g.origin === "idp" || g.origin === "idp_rule") {
    return (
      <Link className={cls} to="/settings/access" search={{ tab: "identity" }}>
        {t("settings.adminAccess.manageIdentity")}
      </Link>
    );
  }
  if (g.scope === "unit" || g.source === "unit") {
    const key =
      g.source === "membership" ? "manageMembership" : g.source === "manager" ? "manageManager" : "manageUnit";
    if (g.unit_kind === "program") {
      return (
        <Link className={cls} to="/settings/programs" search={{ id: g.scope_id }}>
          {t("settings.adminAccess.manageProgram")}
        </Link>
      );
    }
    return (
      <Link className={cls} to="/settings/organization">
        {t(`settings.adminAccess.${key}`)}
      </Link>
    );
  }
  if (g.source === "substitute") {
    return <span className="text-[12px] text-muted">{t("settings.adminAccess.manageSubstitute")}</span>;
  }
  if (g.source === "group") {
    return (
      <Link className={cls} to="/settings/people" search={{ tab: "groups", sel: g.holder_id }}>
        {t("settings.adminAccess.manageGroup")}
      </Link>
    );
  }
  return null;
}
