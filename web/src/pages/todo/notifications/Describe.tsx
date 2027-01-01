import type { Notification } from "../../../api";
import { AccessDescribe } from "../../access/notif";
import { useNotificationText } from "./NotificationText";
import {
  mentionNotice,
  commentNotice,
  roleNotice,
  phaseNotice,
  approvalNotice,
  referentNotice,
} from "./requestNotices";
import { reviewNotice, slaNotice, requirementNotice, documentNotice, riskNotice } from "./complianceNotices";
import { reportNotice, timesheetNotice, projectNotice, programNotice } from "./workNotices";
import {
  adminNotice,
  correctionNotice,
  configNotice,
  externalNotice,
  delegationNotice,
  meetingNotice,
  orgNotice,
  automationNotice,
  aiNotice,
} from "./organizationNotices";
import { budgetNotice } from "./budgetNotice";
import { vulnerabilityNotice } from "./securityNotice";

/** Descrizione comune a «Attività», «Da fare» e al portale dei fornitori. */
export function Describe({ n }: { n: Notification }) {
  const text = useNotificationText(n);
  switch (n.kind) {
    case "mention":
      return mentionNotice(text);
    case "comment":
      return commentNotice(text);
    case "role":
      return roleNotice(text);
    case "phase":
      return phaseNotice(text);
    case "approval":
      return approvalNotice(text);
    case "referent":
      return referentNotice(text);
    case "review":
      return reviewNotice(text);
    case "sla":
      return slaNotice(text);
    case "report":
      return reportNotice(text);
    case "requirement":
      return requirementNotice(text);
    case "document":
      return documentNotice(text);
    case "risk":
      return riskNotice(text);
    case "timesheet":
      return timesheetNotice(text);
    case "project":
      return projectNotice(text);
    case "program":
      return programNotice(text);
    case "access":
      return <AccessDescribe p={n.payload} />;
    case "by_admin":
      return adminNotice(text);
    case "correction":
      return correctionNotice(text);
    case "config_change":
      return configNotice(text);
    case "external_service":
      return externalNotice(text);
    case "delegation":
      return delegationNotice(text);
    case "meeting":
      return meetingNotice(text);
    case "org":
      return orgNotice(text);
    case "automation":
      return automationNotice(text);
    case "ai":
      return aiNotice(text);
    case "budget":
      return budgetNotice(text);
    case "vulnerability":
      return vulnerabilityNotice(text);
  }
  return <>{n.kind}</>;
}
