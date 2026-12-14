import type { DecisionRoute } from "../projectsApi";
import { useT } from "../i18n/react";

export function DecisionPath({ route }: { route?: DecisionRoute }) {
  const t = useT();
  if (!route?.entries.length)
    return (
      <span className="text-muted">{t("progetti.governance.missing")}</span>
    );
  return (
    <span className="grid gap-1 text-[13px] [overflow-wrap:anywhere]">
      {route.entries.map((d, i) => (
        <span key={i} className="flex flex-wrap items-baseline gap-x-2">
          <span className="text-muted">
            {d.mode === "any" && route.entries[i - 1]?.step === d.step
              ? t("progetti.governance.or")
              : d.step}{" "}
            · {t(`progetti.governance.${d.kind}`)}
          </span>
          <strong>{d.label}</strong>
          {d.kind !== "member" && d.names.join(", ")}
          {d.quorum && (
            <span>{t("progetti.governance.quorum", { n: d.quorum })}</span>
          )}
          {d.independent && <span className="font-semibold text-accent">{t("progetti.governance.review")}</span>}
          {!!d.contributors && <span className="text-muted">{t("progetti.governance.omitted", { n: d.contributors })}</span>}
          {d.kind === "group" && d.mode === "any" && d.names.length + d.substitutes.length > 1 && (
            <span className="text-muted">{t("progetti.governance.groupOne")}</span>
          )}
          {d.kind === "group" && d.mode === "any" && d.names.length + d.substitutes.length === 1 && route.entries.filter(e => e.step === d.step).length === 1 && (
            <span className="text-flag">{t("progetti.governance.oneLeft")}</span>
          )}
          {d.kind === "role" && d.names.length > 1 && (
            <span className="text-muted">
              {d.mode === "any"
                ? t("progetti.governance.either")
                : t("progetti.governance.all")}
            </span>
          )}
          {d.substitutes.length > 0 && (
            <span>
              {t("progetti.governance.sub")} · {d.substitutes.join(", ")}
            </span>
          )}
          {d.excluded > 0 && (
            <span className="text-muted">
              {t("progetti.governance.excluded")}
            </span>
          )}
        </span>
      ))}
      {route.gap && (
        <span className="text-flag">{t("progetti.governance.blocked")}</span>
      )}
    </span>
  );
}
