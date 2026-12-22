import { lazy, Suspense, useState, type ReactNode } from "react";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { Loading } from "../../components/ui";
import type { LaunchDraft } from "./launch";

const Identity = lazy(() => import("../admin/AdminIdentity").then((m) => ({ default: m.IdentityTab })));
const Security = lazy(() => import("../admin/Admin").then((m) => ({ default: m.SecurityTab })));
const Members = lazy(() => import("../admin/Admin").then((m) => ({ default: m.MembersTab })));
const Groups = lazy(() => import("../admin/Admin").then((m) => ({ default: m.GroupsTab })));
const Units = lazy(() => import("../budget/OrgConfig").then((m) => ({ default: m.OrgStructure })));
const Team = lazy(() => import("../work/TeamsPage").then((m) => ({ default: m.TeamSetup })));
const Duties = lazy(() => import("../admin/WhoDoesWhat").then((m) => ({ default: m.WhoDoesWhatTab })));

export function GuidedTool({ title, hint, children }: { title: string; hint: string; children: ReactNode }) {
  const [opened, setOpened] = useState(false);
  return (
    <details
      className="min-w-0 border-b border-hair py-2"
      onToggle={(e) => {
        if (e.currentTarget.open) setOpened(true);
      }}
    >
      <summary className="min-h-11 cursor-pointer font-semibold text-accent">
        {title}
        <span className="mt-1 block text-[13px] font-normal text-muted">{hint}</span>
      </summary>
      {opened && (
        <div className="min-w-0 pt-3">
          <Suspense fallback={<Loading />}>{children}</Suspense>
        </div>
      )}
    </details>
  );
}
export function LaunchPeople({ draft }: { draft: LaunchDraft }) {
  const t = useT();
  const [member, setMember] = useState<string>();
  const [group, setGroup] = useState<string>();
  const { modules, access } = draft.plan;
  const enabled = useMe().data?.active_tenant?.modules;
  return (
    <div className="grid min-w-0 gap-3">
      <h2 className="text-xl font-semibold">{t("setupGuide.people")}</h2>
      <p>{t("setupGuide.peopleIntro")}</p>
      {!draft.mail && <p className="text-flag">{t("setupGuide.noMail")}</p>}
      {!draft.local && (access === "local" || access === "mixed") && (
        <p className="text-flag">{t("setupGuide.noLocal")}</p>
      )}
      {!draft.oidc && (access === "oidc" || access === "mixed") && <p className="text-flag">{t("setupGuide.noSso")}</p>}
      {access !== "local" && (
        <GuidedTool title={t("setupGuide.identity")} hint={t("setupGuide.identityHint")}>
          <Identity />
        </GuidedTool>
      )}
      <GuidedTool title={t("setupGuide.security")} hint={t("setupGuide.securityHint")}>
        <Security />
      </GuidedTool>
      <GuidedTool title={t("setupGuide.members")} hint={t("setupGuide.membersHint")}>
        <Members selected={member} onSelect={setMember} />
      </GuidedTool>
      <GuidedTool title={t("setupGuide.units")} hint={t("setupGuide.unitsHint")}>
        <Units embedded />
      </GuidedTool>
      <GuidedTool title={t("setupGuide.groups")} hint={t("setupGuide.groupsHint")}>
        <Groups selected={group} onSelect={setGroup} />
      </GuidedTool>
      {modules.includes("work") && (
        <GuidedTool title={t("setupGuide.team")} hint={t("setupGuide.teamHint")}>
          {enabled?.work === false ? t("setupGuide.off") : <Team embedded />}
        </GuidedTool>
      )}
      <GuidedTool title={t("setupGuide.duties")} hint={t("setupGuide.dutiesHint")}>
        <Duties />
      </GuidedTool>
    </div>
  );
}
