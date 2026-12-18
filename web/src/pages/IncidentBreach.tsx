// Fascia «Possibile violazione di dati personali» nella scheda dell'incidente: chi gestisce l'incidente vede la scadenza del Garante e se il DPO è stato avvisato, anche
// senza i permessi della privacy. Il calcolo è quello della Vista DPO (privacy/breaches.go).
import { Link } from "@tanstack/react-router";
import type { IncidentPrivacy } from "../riskApi";
import { useMe } from "../shell";
import { useT } from "../i18n/react";
import { Countdown, dateTime } from "./riskUi";

export function IncidentBreach({ p }: { p: IncidentPrivacy }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const dpoView = ["*", "privacy.read", "privacy.write"].some((x) => perms.includes(x));
  const pending = p.status === "open" || p.status === "overdue";
  const toAssess = p.status === "to_assess";
  const dpos = p.dpos.join(", ");
  return (
    <section
      role={pending ? "alert" : undefined}
      aria-label={t("application.breach.title")}
      data-testid="violazione-dati"
      className={`flex flex-col gap-1 border-l-[3px] pl-3 text-[13px] ${p.status === "overdue" ? "border-danger" : pending ? "border-flag" : "border-rule"}`}
    >
      <p className="m-0 font-semibold">
        {toAssess ? t("privacy.page.incidenteTitolo") : t("application.breach.title")}
      </p>
      <p className="m-0">
        {p.source === "application"
          ? t("application.breach.why.application", { apps: p.applications.join(", ") })
          : t(`application.breach.why.${p.source}`)}
      </p>
      {pending && (
        <p className="m-0 flex flex-wrap items-baseline gap-x-2">
          <span>{t("application.breach.deadline", { when: dateTime(p.deadline_at) })}</span>
          <Countdown due={p.deadline_at} />
        </p>
      )}
      {toAssess && <p className="m-0">{t("privacy.page.incidenteDaValutare")}</p>}
      {p.status === "notified" && (
        <p className="m-0">{t("application.breach.notified", { when: dateTime(p.notified_at) })}</p>
      )}
      {p.status === "notified_late" && (
        <p className="m-0">{t("application.breach.notifiedLate", { when: dateTime(p.notified_at) })}</p>
      )}
      {p.status === "not_required" && <p className="m-0">{t("application.breach.notRequired")}</p>}
      {(pending || toAssess) && (
        <p className="m-0 text-muted">
          {p.dpos.length === 0
            ? t("application.breach.noDpo")
            : p.alerted_at
              ? t("application.breach.alerted", { dpos, when: dateTime(p.alerted_at) })
              : t("application.breach.toAlert", { dpos })}
        </p>
      )}
      {dpoView && (
        <Link
          to="/privacy"
          search={{ scheda: "violazioni" }}
          className="self-start text-[12.5px] text-accent underline"
        >
          {t("application.breach.open")}
        </Link>
      )}
    </section>
  );
}
