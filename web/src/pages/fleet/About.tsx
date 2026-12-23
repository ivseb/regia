// I dati dell'applicazione letti dal catalogo: qui si leggono, si cambiano nella scheda. È lo stesso catalogo di
// Architettura, e resta leggibile anche quando quel modulo è spento.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { useT } from "../../i18n/react";
import { Criticality } from "../../components/ui";
import { fmtMinutes } from "../continuity/continuityModel";
import { dataText } from "../ea/ApplicationData";
import { Sezione } from "../devsecops/parts";
import { names } from "../reach/parts";
import type { FleetApp } from "../../api/fleetApi";

export function About({ application, a }: { application: string; a?: FleetApp }) {
  const t = useT();
  const app = useQuery({ queryKey: ["element", application], queryFn: () => api.element(application), retry: false })
    .data?.application;
  if (!app) return null;
  const rows: [string, ReactNode][] = [
    [
      t("work.elementsections.criticality"),
      <Criticality key="c" value={app.criticality} critical={app.supports_critical_function} wrap />,
    ],
    [t("work.elementsections.data"), dataText(app)],
    [t("work.elementsections.teamOwner"), app.team],
    [t("work.elementsections.logicalAssets"), app.assets.join(", ")],
    [t("application.origin"), t(`application.origin.${app.origin ?? "internal"}`)],
    [t("fleet.d.platforms"), a?.platforms.length ? names(a.platforms) : app.hosting],
    [
      t("application.rtoRpo"),
      (app.rto_minutes != null || app.rpo_minutes != null) &&
        `${fmtMinutes(app.rto_minutes)} / ${fmtMinutes(app.rpo_minutes)}`,
    ],
    [t("fleet.d.uses"), a?.via.length ? names(a.via) : ""],
  ];
  return (
    <Sezione title={t("fleet.d.about")} testid="fleet-about">
      {app.description?.trim() && <p className="mt-3 mb-0 max-w-[90ch]">{app.description}</p>}
      <dl className="m-0 mt-3 grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2 lg:grid-cols-4">
        {rows
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="min-w-0 border-b border-hair pb-2">
              <dt className="text-[12.5px] text-muted">{k}</dt>
              <dd className="m-0 min-w-0 [overflow-wrap:anywhere]">{v}</dd>
            </div>
          ))}
      </dl>
      <Link to="/e/$key" params={{ key: application }} className="mt-3 self-start">
        {t("fleet.d.edit")}
      </Link>
    </Sezione>
  );
}
