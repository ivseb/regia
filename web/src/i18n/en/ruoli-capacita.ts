import type { Translation } from "../types";
import type it from "../it/ruoli-capacita";

export default {
  "ruoli.apri": "What it can do",
  "ruoli.titolo": "what someone with this role can do",
  "ruoli.aiuto.apri": "Explanation: what a role can do",
  "ruoli.aiuto.testo":
    "Tick what this role can do on the objects where it is assigned. The name of the role does not matter: the boxes do. The starting boxes do what these roles have always done.",
  "ruoli.cap.plans": "Can plan the project",
  "ruoli.cap.plans.aiuto":
    "Edits the plan and decides on progress and deliveries of the projects where it holds the role.",
  "ruoli.cap.plans_part": "Can plan its own part of the project",
  "ruoli.cap.plans_part.aiuto":
    "On the work package where it holds the role, adds activities and milestones and writes the cost estimate. The rest of the project stays with whoever coordinates it.",
  "ruoli.cap.single": "Only one per object",
  "ruoli.cap.single.aiuto":
    "Each object has a single holder of the role: assigning it to someone else replaces the previous one, and you must say why.",
  "ruoli.cap.creates_project": "Can create the project from the request",
  "ruoli.cap.creates_project.aiuto": "Once the request is approved, it can turn it into the project.",
  "ruoli.cap.manages_documents": "Can manage the document plan",
  "ruoli.cap.manages_documents.aiuto": "Chooses which documents the project needs and at which phase.",
  "ruoli.cap.edits_demand": "Can edit the request data",
  "ruoli.cap.edits_demand.aiuto":
    "Changes the title, estimates and other request data even without the edit permission.",
  "ruoli.nomina.titolo": "who appoints it",
  "ruoli.nomina.aiuto":
    "If you pick someone, only they can assign this role on an object; the administrator always can. If you pick nobody, the usual rule applies.",
  "ruoli.nomina.ruoli": "Anyone with one of these roles on the object",
  "ruoli.nomina.organi": "Members of a body of this type",
  "ruoli.nomina.team": "The team lead",
  "ruoli.nomina.organo": "Body: {kind}",
  "ruoli.nomina.fase": "In which phase it is appointed",
  "ruoli.nomina.fase.aiuto": "For now it is only a reminder kept next to the role.",
  "ruoli.nomina.fase.segnaposto": "For example: Planning",
  "ruoli.salva": "Save",
  "ruoli.salvato": "Saved",
} satisfies Translation<typeof it>;
