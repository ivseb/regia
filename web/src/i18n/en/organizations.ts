// Traduzione inglese di it/organizations.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/organizations";

export default {
  "organizations.path": "platform / organizations",
  "organizations.title": "Organizations",
  "organizations.manage": "Manage organizations",
  "organizations.confidential": "This page is only for the instance's super administrator.",
  "organizations.intro":
    "An organization is a separate space with its own people, data and settings: nothing in one is visible in the others. When you create one you become its administrator with your own account.",
  "organizations.entra": "Enter",

  "organizations.nuova.title": "New organization",
  "organizations.nuova.nome": "Name",
  "organizations.nuova.slug": "Identifier",
  "organizations.nuova.slugHelp":
    "Lowercase letters, digits and hyphens (2 to 63 characters). It cannot be changed later.",
  "organizations.nuova.lingua": "Language",
  "organizations.nuova.linguaHelp": "The language of the starting names of types, phases, roles and processes.",
  "organizations.nuova.valuta": "Base currency",
  "organizations.nuova.otherAdmin": "Another administrator (optional)",
  "organizations.nuova.otherAdminHelp": "If you write an address, that person is invited as an administrator.",
  "organizations.nuova.crea": "Create organization",
  "organizations.nuova.creating": "Creating…",

  "organizations.fatto.title": "“{name}” is ready",
  "organizations.fatto.testo":
    "You are already an administrator: enter to get started. We take you to “Start here”, where you can also pick a starting template for your type of company.",
  "organizations.fatto.altra": "Create another organization",

  "organizations.persone.title": "How to bring people in",
  "organizations.persone.passo1": "Enter the organization with “Enter”.",
  "organizations.persone.passo2": "Open Configuration → People and access.",
  "organizations.persone.passo3":
    "Press “Add person”, choose “Invite”, write the email and the role: the person receives a link to sign in.",
  "organizations.persone.nota":
    "Anyone who already has an account on this instance keeps it: with the same email they also join the new organization and switch between them from the menu at the top.",
  "organizations.persone.vai": "Enter and open People and access",

  "organizations.invitation.inviato": "Invitation emailed to {email}.",
  "organizations.invitation.copy":
    "Invitation ready for {email}: this instance does not send email, so copy the link and hand it over yourself.",
  "organizations.invitation.link": "Invitation link",
  "organizations.invitation.errore":
    "The organization was created, but inviting the other administrator failed: you can retry from People and access.",

  "organizations.elenco.title": "Organizations on this instance",
  "organizations.elenco.persone": { one: "{count} person", other: "{count} people" },
  "organizations.elenco.attiva": "You are here",
  "organizations.stato.attiva": "Active",
  "organizations.stato.sospesa": "Suspended",
  "organizations.stato.etichetta": "Status",
  "organizations.rename": "Rename",
  "organizations.rename.nome": "Name of the organization {name}",
  "organizations.rename.salva": "Save",
  "organizations.rename.annulla": "Cancel",
  "organizations.suspend": "Suspend",
  "organizations.suspend.safe": "Yes, suspend",
  "organizations.suspend.effect":
    "Members will not be able to enter until you reactivate it. The data stays: nothing is deleted. To delete it for good, suspend it first.",
  "organizations.suspend.same": "You can't suspend the organization you are working in: enter another one.",
  "organizations.reactivate": "Reactivate",
  "organizations.delete": "Delete",
  "organizations.delete.title": "Delete “{name}” forever?",
  "organizations.delete.what": {
    one: "Everything in it is deleted: requests, projects, documents, settings, the log and the roles of {count} person. This can't be undone.",
    other:
      "Everything in it is deleted: requests, projects, documents, settings, the log and the roles of {count} people. This can't be undone.",
  },
  "organizations.delete.stays":
    "People's accounts stay: anyone who also works in other organizations carries on as before. The identifier becomes free again.",
  "organizations.delete.confirm": "To confirm, type the identifier: {slug}",
  "organizations.delete.do": "Delete forever",
  "organizations.delete.doing": "Deleting…",
  "organizations.delete.cancel": "Cancel",
  "organizations.deleted.title": "Deleted organizations",
  "organizations.deleted.by": "Deleted on {date} by {name}",
  "organizations.deleted.on": "Deleted on {date}",
  "organizations.altrove": '{key} is in your other organization "{name}", not in this one.',
  "organizations.vaiA": 'Go to "{name}"',
  "organizations.conDaFare": {
    zero: "{name} · nothing to do",
    one: "{name} · {count} to do",
    other: "{name} · {count} to do",
  },
  "organizations.suspendedBetween": "{name} (suspended)",

  "organizations.sospesa.title": "Organization suspended",
  "organizations.sospesa.testo": {
    one: "The organization “{name}” is suspended. Contact the instance administrator.",
    other: "The organizations {name} are suspended. Contact the instance administrator.",
  },

  "organizations.elenco.nonMember": "You are not a member",
  "organizations.enterExOfficio": "Enter as administrator",
  "organizations.automatically.effect":
    "Entering makes you a member with the administrator role: you will appear in People and access and in the organization's audit log.",
  "organizations.altre": "Others (you join as administrator)",
} satisfies Translation<typeof it>;
