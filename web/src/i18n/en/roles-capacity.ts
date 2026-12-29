// Traduzione inglese di it/roles-capacity.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/roles-capacity";

export default {
  "roles.open": "What it can do",
  "roles.titolo": "what someone with this role can do",
  "roles.aiuto.open": "Explanation: what a role can do",
  "roles.aiuto.testo":
    "Tick what this role can do on the objects where it is assigned. The name of the role does not matter: the boxes do. The starting boxes do what these roles have always done.",
  "roles.cap.plans": "Can plan the project",
  "roles.cap.plans.aiuto":
    "Edits the plan and decides on progress and deliveries of the projects where it holds the role.",
  "roles.cap.plans_part": "Can plan its own part of the project",
  "roles.cap.plans_part.aiuto":
    "On the work package where it holds the role, adds activities and milestones and writes the cost estimate. The rest of the project stays with whoever coordinates it.",
  "roles.cap.single": "Only one per object",
  "roles.cap.single.aiuto":
    "Each object has a single holder of the role: assigning it to someone else replaces the previous one, and you must say why.",
  "roles.cap.creates_project": "Can create the project from the request",
  "roles.cap.creates_project.aiuto": "Once the request is approved, it can turn it into the project.",
  "roles.cap.manages_documents": "Can manage the document plan",
  "roles.cap.manages_documents.aiuto": "Chooses which documents the project needs and at which phase.",
  "roles.cap.edits_demand": "Can edit the request data",
  "roles.cap.edits_demand.aiuto":
    "Changes the title, estimates and other request data even without the edit permission.",
  "roles.cap.verifies_estimate": "Can check the estimate",
  "roles.cap.verifies_estimate.aiuto":
    "Reads the estimate written by the requester and confirms it. If it changes later, they read it again.",
  "roles.nomina.titolo": "who appoints it",
  "roles.nomina.aiuto":
    "If you pick someone, only they can assign this role on an object; the administrator always can. If you pick nobody, the usual rule applies.",
  "roles.nomina.ruoli": "Anyone with one of these roles on the object",
  "roles.nomina.organi": "Members of a body of this type",
  "roles.nomina.team": "The team lead",
  "roles.nomina.organo": "Body: {kind}",
  "roles.nomina.fase": "In which phase it is appointed",
  "roles.nomina.fase.aiuto": "For now it is only a reminder kept next to the role.",
  "roles.nomina.fase.segnaposto": "For example: Planning",
  "roles.salva": "Save",
  "roles.salvato": "Saved",
} satisfies Translation<typeof it>;
