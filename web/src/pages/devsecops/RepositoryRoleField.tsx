import { repositoryRoles, type RepositoryRole } from "../../api/applicationSourcesApi";
import { tr } from "../../i18n/core";
import { Select } from "../../components/select";

export function roleLabel(role?: RepositoryRole) {
  return role ? tr(`context.source.role.${role}`) : "";
}

export function RoleDetails({ role, checks = false }: { role: RepositoryRole; checks?: boolean }) {
  return (
    <span className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
      <strong className="text-[13px]">{roleLabel(role)}</strong>
      <small className="text-muted">
        {tr(`context.source.effect.${role}`)}
        {role === "documentation" && " " + tr(checks ? "context.source.checksOn" : "context.source.checksOff")}
      </small>
    </span>
  );
}

export function RepositoryRoleField({
  role,
  change,
  compact = false,
}: {
  role: RepositoryRole;
  change: (role: RepositoryRole) => void;
  compact?: boolean;
}) {
  return (
    <div className="grid min-w-0 gap-1">
      <label className="flex flex-col gap-1">
        <span className="label">{tr("context.source.role")}</span>
        <Select className="field" value={role} onChange={(e) => change(e.target.value as RepositoryRole)}>
          {repositoryRoles.map((r) => (
            <option key={r} value={r}>
              {roleLabel(r)}
            </option>
          ))}
        </Select>
      </label>
      {(!compact || role !== "application") && (
        <small className="text-muted">{tr(`context.source.effect.${role}`)}</small>
      )}
    </div>
  );
}
