// «Lavori»: progetti, richieste e incidenti che toccano l'applicazione adesso. Un elenco vuoto non si mostra.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { App360 } from "../../../api/summaryApi";
import { projectKeys, projectsApi } from "../../../api/projectsApi";
import { ErrorNote, Loading, ago } from "../../../components/ui";
import { useT } from "../../../i18n/react";
import { moduleOn } from "../../../modules";
import { useMe } from "../../../shell";
import { Block, BriefKey, keyCls } from "../../demand/summaryParts";
import { ApplicationProjects } from "../../projects/ApplicationProjects";
import { useAround } from "./data";

export function WorkTab({ appKey }: { appKey: string }) {
  const t = useT();
  const around = useAround(appKey);
  const on = moduleOn(useMe().data, "projects");
  const projects = useQuery({
    queryKey: projectKeys.application(appKey),
    queryFn: () => projectsApi.applicationProjects(appKey),
    enabled: on,
  });
  const s = around.data;
  if (around.isPending || (on && projects.isPending)) return <Loading className="text-muted" />;
  if (!s) return <ErrorNote error={around.error} />;
  const touched = !!projects.data?.items.length;
  if (!touched && !projects.error && s.requests.length === 0 && s.incidents.length === 0)
    return <p className="m-0 text-muted">{t("ea.application.noWork")}</p>;
  return (
    <div className="flex min-w-0 flex-col gap-6">
      {s.requests.length > 0 && <Requests s={s} />}
      {s.incidents.length > 0 && <Incidents s={s} />}
      {touched && <ApplicationProjects appKey={appKey} />}
      <ErrorNote error={projects.error} />
    </div>
  );
}

function Requests({ s }: { s: App360 }) {
  const t = useT();
  return (
    <Block
      title={t("summary.app.requests")}
      aside={
        s.requests_open > s.requests.length ? (
          <span className="font-mono text-[11.5px] text-muted tabular">{s.requests_open}</span>
        ) : undefined
      }
    >
      <ul className="m-0 flex list-none flex-col p-0">
        {s.requests.map((r) => (
          <li key={r.key} className="flex flex-col border-b border-hair py-1.5">
            <span className="flex flex-wrap items-baseline gap-x-2">
              <Link to="/e/$key" params={{ key: r.request_key }} className={`${keyCls} no-underline`}>
                {r.request_key}
              </Link>
              <span className="min-w-0 flex-[1_1_10rem] break-words">{r.request_title}</span>
            </span>
            <span className="text-[12.5px] text-muted">
              <Link to="/e/$key" params={{ key: r.key }} className="text-muted">
                {r.key}
              </Link>{" "}
              · {t("summary.app.requestLine", { request: r.state, stage: r.request_state })}
            </span>
          </li>
        ))}
      </ul>
    </Block>
  );
}

function Incidents({ s }: { s: App360 }) {
  const t = useT();
  return (
    <Block title={t("summary.app.incidents")} attention={s.incidents_open > 0}>
      <ul className="m-0 flex list-none flex-col p-0">
        {s.incidents.map((i) => (
          <li key={i.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
            <BriefKey k={i.key} noAccess={i.no_access} />
            <span className="min-w-0 flex-[1_1_10rem] break-words">{i.title}</span>
            <span className="text-[12.5px] text-muted">
              {i.state}
              {i.major && (
                <>
                  {" "}
                  · <span className="font-semibold text-danger">{t("summary.app.incidentMajor")}</span>
                </>
              )}{" "}
              · {ago(i.detected_at)}
              {i.no_access && <> · {t("reads.link.noAccess")}</>}
            </span>
          </li>
        ))}
      </ul>
    </Block>
  );
}
