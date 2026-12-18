// Usability review, fourth wave (4B): control scopes (G31), handover on suspension (G36),
// requirement editing (G26), document spaces and templates (F16, F17), risks reported by anyone
// (F18), deletion and archiving (F20).
import type { Translation } from "../types";
import type it from "../it/usabilita-4b";

export default {
  "usabilita.b4.salva": "Save",

  "usabilita.b4.req.ambitoAiuto":
    "Narrowing the scope to one application removes the other applications' cells, but only if they are still to do: cells already implemented, verified or in exception stay, and then the scope can't change. Whoever implements the requirement stays the same: change them from the roles.",
  "usabilita.b4.req.verificatoFirmato":
    "A “Verified” outcome is signed and is never reopened: it stays as proof. If it no longer holds, create a new requirement for the same application and verify it again.",
  "usabilita.b4.req.modifica": "Edit",
  "usabilita.b4.req.modulo": "Edit requirement",
  "usabilita.b4.req.nota":
    "Title and text are changed at the top, on the element. The verification criterion can change until the requirement is being implemented.",

  "usabilita.b4.scopes.nonSiApplica": "Doesn't apply here",
  "usabilita.b4.scopes.motivazione": "Why doesn't the control apply to {scope}?",
  "usabilita.b4.scopes.conferma": "Exclude this scope",
  "usabilita.b4.scopes.esclusi": "Where it doesn't apply",
  "usabilita.b4.scopes.nonApplicabile": "not applicable",
  "usabilita.b4.scopes.daRegola": "not applicable by rule {rule}",
  "usabilita.b4.scopes.riapplica": "Applies again",
  "usabilita.b4.scopes.decisoDa": "Decided by {who} on {date}",
  "usabilita.b4.scopes.inAttesa": "Decision sent: it takes effect when a second owner approves it.",
  "usabilita.b4.scopes.inAttesaRiga": "not applicable, awaiting approval",

  "usabilita.b4.ho.niente": "Nothing is left without an owner: no roles, approvals, teams, spaces or delegations.",
  "usabilita.b4.ho.titolo": {
    one: "Suspending {who} leaves {count} thing without an owner:",
    other: "Suspending {who} leaves {count} things without an owner:",
  },
  "usabilita.b4.ho.kind.role": "Roles on open elements",
  "usabilita.b4.ho.kind.control": "Controls they own",
  "usabilita.b4.ho.kind.approval": "Approvals awaiting their decision",
  "usabilita.b4.ho.kind.body": "Chair, secretary or member of boards and committees",
  "usabilita.b4.ho.kind.team": "Teams they lead",
  "usabilita.b4.ho.kind.space": "Spaces they own",
  "usabilita.b4.ho.kind.unit": "Organizational units they manage",
  "usabilita.b4.ho.kind.review_team": "Review teams they lead",
  "usabilita.b4.ho.kind.config": "Configuration delegations",
  "usabilita.b4.ho.kind.delegation": "Substitutions where they are the substitute",
  "usabilita.b4.ho.ruolo": "{role} of “{title}” ({type})",
  "usabilita.b4.ho.passo": "“{title}”, step {step}",
  "usabilita.b4.ho.delegaArea": "{area}: the whole area",
  "usabilita.b4.ho.delegaOggetto": "{area}: {key}",
  "usabilita.b4.ho.sostituto": "substitutes {who} until {until}",
  "usabilita.b4.ho.sostitutiNota":
    "Substitutions where they are the substitute are closed: whoever named them picks someone else.",
  "usabilita.b4.ho.passaA": "Hand everything over to",
  "usabilita.b4.ho.passaESospendi": "Hand over and suspend",
  "usabilita.b4.ho.sospendiSenza": "Suspend without handing over",
  "usabilita.b4.ho.motivo": "Handover for the suspension of {who}",
  "usabilita.b4.ho.parziale":
    "{moved} items handed over, {failed} not: the suspension waits. Fix the rows with an error or suspend without handing them over.",

  "usabilita.b4.kb.archivioTitolo": "Archiving",
  "usabilita.b4.kb.archivioAiuto":
    "An archived space leaves the documents list. Its pages stay readable by whoever could see them and links keep working. You can restore it at any time.",
  "usabilita.b4.kb.archivia": "Archive space",
  "usabilita.b4.kb.archivioConferma": "Archive “{name}”?",
  "usabilita.b4.kb.archiviato": "This space is archived: it no longer appears in the documents list.",
  "usabilita.b4.kb.ripristina": "Restore space",
  "usabilita.b4.kb.archiviati": { one: "{count} archived space", other: "{count} archived spaces" },
  "usabilita.b4.kb.apriImpostazioni": "Settings",

  "usabilita.b4.tpl.revisione": "Periodic review",
  "usabilita.b4.tpl.revisioneAiuto": "Pages created from this template ask for a review after this period.",
  "usabilita.b4.tpl.senzaRevisione": "No periodic review",
  "usabilita.b4.tpl.ogniMesi": { one: "Review every month", other: "Review every {count} months" },
  "usabilita.b4.tpl.archiviato": "Archived",
  "usabilita.b4.tpl.archiviatoAiuto":
    "An archived template is no longer used for new pages; pages already created don't change.",

  "usabilita.b4.risk.segnala": "Report a risk",
  "usabilita.b4.risk.invia": "Report the risk",
  "usabilita.b4.risk.nota": "The risk manager decides the owner, residual risk and treatment.",

  "usabilita.b4.del.titolo": "Deletion",
  "usabilita.b4.del.aiuto": "It has no history: if it's a duplicate or was created by mistake, you can delete it.",
  "usabilita.b4.del.elimina": "Delete",
  "usabilita.b4.del.conferma":
    "Delete the element? It disappears from lists and searches; the audit log keeps a record.",
  "usabilita.b4.del.confermaLegami": {
    one: "Delete the element? {count} link with other elements is removed too.",
    other: "Delete the element? {count} links with other elements are removed too.",
  },
  "usabilita.b4.del.storia": "It can't be deleted because it has a history ({what}): close it through its process.",
  "usabilita.b4.del.b.children": { one: "{count} child element", other: "{count} child elements" },
  "usabilita.b4.del.b.comments": { one: "{count} comment", other: "{count} comments" },
  "usabilita.b4.del.b.attachments": { one: "{count} attachment", other: "{count} attachments" },
  "usabilita.b4.del.b.approvals": { one: "{count} approval", other: "{count} approvals" },
  "usabilita.b4.del.b.work_logs": { one: "{count} time entry", other: "{count} time entries" },
  "usabilita.b4.del.b.evidence": { one: "{count} piece of evidence", other: "{count} pieces of evidence" },
  "usabilita.b4.del.b.deployments": { one: "{count} release", other: "{count} releases" },
  "usabilita.b4.team.archivia": "Archive team",
  "usabilita.b4.team.conferma":
    "Archive “{name}”? It leaves lists, boards and capacity; time entries and assignments stay.",
  "usabilita.b4.team.archiviati": { one: "{count} archived team", other: "{count} archived teams" },
  "usabilita.b4.team.ripristina": "Restore",
} satisfies Translation<typeof it>;
