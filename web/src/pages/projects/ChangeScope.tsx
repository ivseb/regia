import type { ChangeRequest } from "../../api/projectsApi";
import { useT } from "../../i18n/react";

/** Che cosa esce e che cosa entra nel progetto con la variazione: chi firma lo legge per nome, non solo «perimetro». */
export function ChangeScope({ cr }: { cr: ChangeRequest }) {
  const t = useT();
  const names = (kind: "scope_removed" | "scope_added") =>
    cr.deviations.filter((d) => d.kind === kind).map((d) => d.title || t("projects.scope.hidden"));
  const removed = names("scope_removed");
  const added = names("scope_added");
  if (removed.length + added.length === 0) return null;
  return (
    <dl className="m-0 flex flex-col gap-1" data-testid="cr-perimetro">
      {removed.length > 0 && (
        <div className="flex flex-wrap gap-x-2">
          <dt className="text-muted">{t("projects.scope.out")}</dt>
          <dd className="m-0 font-semibold break-words">{removed.join(", ")}</dd>
        </div>
      )}
      {added.length > 0 && (
        <div className="flex flex-wrap gap-x-2">
          <dt className="text-muted">{t("projects.scope.in")}</dt>
          <dd className="m-0 font-semibold break-words">{added.join(", ")}</dd>
        </div>
      )}
      {removed.length > 0 && cr.status === "pending" && (
        <div className="text-muted">{t("projects.scope.ifDecided")}</div>
      )}
    </dl>
  );
}

/** La voce resta nel piano finché chi firma decide se toglierla. */
export function RemovalAsked({ changeKey, long = false }: { changeKey?: string; long?: boolean }) {
  const t = useT();
  if (!changeKey) return null;
  if (long)
    return (
      <p className="m-0 max-w-3xl border-l-2 border-flag pl-3 text-[13px]" role="status" data-testid="voce-da-togliere">
        {t("projects.scope.asked", { key: changeKey })}
      </p>
    );
  return (
    <span className="border border-flag px-1.5 py-0.5 text-[11px] whitespace-nowrap" data-testid="voce-da-togliere">
      {t("projects.scope.askedShort", { key: changeKey })}
    </span>
  );
}
