import { lazy } from "react";
import { useMe } from "../shell";
import { useT } from "../i18n/react";
import { moduleOn, type ModuleKey } from "../modules";
import type { Plan } from "../launch";
import type { Key } from "../i18n/core";
import { GuidedTool } from "./LaunchPeople";

const Calendar = lazy(() => import("./Calendars").then((m) => ({ default: m.CalendariPageForm })));
const Portal = lazy(() => import("./PortalCatalogConfig").then((m) => ({ default: m.PortalCatalogConfigForm })));
const Projects = lazy(() => import("./projects/ProjectSettings").then((m) => ({ default: m.SettingsForm })));
const Testing = lazy(() => import("./test/TestConfigPage").then((m) => ({ default: m.TestConfigPageForm })));
const Gate = lazy(() => import("./GateConfig").then((m) => ({ default: m.GateConfigPageForm })));
const Approvers = lazy(() => import("./whoApproves/WhoApproves").then((m) => ({ default: m.WhoApproves })));
const tools: Partial<Record<ModuleKey, Record<string, string>>> = {
  discovery: { discoverySetup: "/discovery" },
  demand: { flow: "/processi", reviews: "/configurazione/valutazioni", bodies: "/governance", budget: "/budget" },
  work: { board: "/tempo/team" },
  knowledge: { docs: "/documenti", templates: "/documenti/modelli-comuni" },
  architecture: { applications: "/architettura", map: "/architettura/mappa" },
  grc: { frameworks: "/conformita?tab=cataloghi", risks: "/rischi" },
  continuity: { bia: "/architettura/continuita/bia", recovery: "/architettura/continuita/test" },
  devsecops: { connect: "/configurazione/collegamenti", prepare: "/devsecops/vulnerabilita/prepara" },
};
export function LaunchProcesses({ plan }: { plan: Plan }) {
  const t = useT();
  const me = useMe().data;
  return (
    <div className="grid min-w-0 gap-4">
      <h2 className="text-xl font-semibold">{t("setupGuide.rules")}</h2>
      <p>{t("setupGuide.processHint")}</p>
      <GuidedTool title={t("setupGuide.calendar")} hint={t("setupGuide.calendarHint")}>
        <Calendar embedded />
      </GuidedTool>
      {plan.modules.includes("demand") && moduleOn(me, "demand") && (
        <GuidedTool title={t("setupGuide.entry")} hint={t("setupGuide.entryHint")}>
          <Portal embedded />
        </GuidedTool>
      )}
      {plan.modules.map((k) => (
        <GuidedTool key={k} title={t(`setupGuide.${k}` as Key)} hint={t(`setupGuide.${k}Hint` as Key)}>
          {!moduleOn(me, k) ? (
            <p className="text-flag">{t("setupGuide.off")}</p>
          ) : (
            <>
              <div className="flex flex-wrap gap-2">
                {Object.entries(tools[k] ?? {}).map(([id, path]) => (
                  <a key={id} href={path} className="btn">
                    {t(`setupGuide.${id}` as Key)}
                  </a>
                ))}
              </div>
              {k === "projects" && <Projects />}
              {k === "testing" && <Testing embedded />}
              {k === "devsecops" && <Gate embedded />}
            </>
          )}
        </GuidedTool>
      ))}
      <GuidedTool title={t("setupGuide.sign")} hint={t("setupGuide.signHint")}>
        <Approvers />
      </GuidedTool>
      <a className="justify-self-start text-accent underline" href="/configurazione/import">
        {t("setupGuide.import")}
      </a>
    </div>
  );
}
