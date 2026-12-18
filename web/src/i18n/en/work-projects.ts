// Traduzione inglese di it/work-projects.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-projects";

export default {
  "work.notifications.kind.project.label": "Projects",
  "work.notifications.kind.project.hint":
    "Conflicts between projects on applications, supplier progress claims and deliveries to accept",
  "work.notifications.project.conflict":
    "<f>{project}</f> and <f>{other}</f> both change {application} in the same period, until {until}",
  "work.notifications.project.claim_submitted":
    "{actor} submitted progress claim {number} for <b>{work_package}</b>: <f>it needs your decision</f>",
  "work.notifications.project.deliverable_delivered": "{actor} delivered {key}: <f>it needs your decision</f>",
  "work.notifications.project.dependency_late":
    "<f>{milestone}</f> of {other} is now due on {date}, <d>after {need}</d> when {project} needs it",
  "work.notifications.project.plain": "Project update: {key}",
} satisfies Translation<typeof it>;
