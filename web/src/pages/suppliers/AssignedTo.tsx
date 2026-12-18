// Scheda dell'applicazione: a quale fornitore è affidata e fino a quando (GET /supplier-assignments).
// Chi gestisce i fornitori ha il collegamento alla gestione; senza affidamenti gli altri non vedono nulla.
// Con il modulo DevSecOps spento non compare (e non chiama l'API, che risponderebbe 404).
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { fornitoriApi } from "../../suppliersApi";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { giornoTesto } from "./parts";

export function AssignedTo({ appKey }: { appKey: string }) {
  const t = useT();
  const on = moduleOn(useMe().data, "devsecops");
  const q = useQuery({
    queryKey: ["supplier-assignments", appKey],
    queryFn: () => fornitoriApi.ofApplication(appKey),
    staleTime: 60_000,
    enabled: on,
  });
  const live = (q.data?.items ?? []).filter((a) => a.state === "active" || a.state === "scheduled");
  const manage = !!q.data?.can_manage;
  if (!on || (live.length === 0 && !manage)) return null;
  return (
    <div className="flex flex-col gap-1 text-[13px]" data-testid="affidata-a">
      {live.map((a) => (
        <p key={a.id} className="m-0 flex flex-wrap items-baseline gap-x-2">
          <span>
            <Trans
              k={a.state === "active" ? "fornitori.app.active" : "fornitori.app.scheduled"}
              params={{ end: giornoTesto(a.ends_on), start: giornoTesto(a.starts_on) }}
              slots={{ supplier: <span className="font-semibold">{a.supplier}</span> }}
            />
          </span>
          {manage && (
            <Link
              to="/configurazione/fornitori"
              search={{ sel: a.supplier_id }}
              className="text-[12px] text-accent underline"
            >
              {t("fornitori.app.manage")}
            </Link>
          )}
        </p>
      ))}
      {live.length === 0 && manage && (
        <p className="m-0 text-muted">
          {t("fornitori.app.none")}{" "}
          <Link to="/configurazione/fornitori" className="text-[12px] text-accent underline">
            {t("fornitori.app.assign")}
          </Link>
        </p>
      )}
    </div>
  );
}
