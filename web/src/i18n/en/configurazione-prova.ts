import type { Translation } from "../types";
import type it from "../it/configurazione-prova";

export default {
  "configurazione.prova.path": "configuration / test environment",
  "configurazione.prova.title": "Test environment",
  "configurazione.prova.nav": "Test environment",
  "configurazione.prova.intro":
    "Before changing the processes, types, fields and release gates in use, try them in a test environment: a separate copy of the configuration. When it works, promote to the main one only what you choose.",

  "configurazione.prova.scope.title": "What is copied and what is promoted",
  "configurazione.prova.scope.copia": "Copied:",
  "configurazione.prova.scope.copiaTesto":
    "types, fields and options, spaces, published processes, release gates, governance bodies, evaluation types, requirement catalogs and module settings. On request, also a small sample of items with generic titles and no texts, values or people.",
  "configurazione.prova.scope.promuovi": "Promoted:",
  "configurazione.prova.scope.promuoviTesto":
    "fields (with options), types (with their fields), processes (as a new published version: requests already started stay on theirs, move them from the Processes page), release gates, governance bodies and requirement catalogs. Every promotion goes into the audit log of both environments.",
  "configurazione.prova.scope.no": "Neither copied nor promoted:",
  "configurazione.prova.scope.noTesto":
    "people, roles and permissions, real data and documents, amounts and budgets, control applicability and effectiveness rules, integrations and tokens.",

  "configurazione.prova.none.title": "You do not have a test environment yet",
  "configurazione.prova.none.text":
    "Creating it sets up a test organization linked to this one, of which you are the administrator. You find it in the organization menu; a bar at the top always reminds you where you are.",
  "configurazione.prova.none.sample": "Include an anonymized sample of items",
  "configurazione.prova.none.sampleHelp":
    "A few items per type, with a generic title and no texts, field values or people.",
  "configurazione.prova.none.create": "Create the test environment",
  "configurazione.prova.none.creating": "Creating the test environment…",

  "configurazione.prova.linked.title": "Linked test environment",
  "configurazione.prova.linked.inProva": "You are in the test environment",
  "configurazione.prova.linked.prova": "The test environment is “{name}”.",
  "configurazione.prova.linked.principale":
    "The main one is “{name}”. Here you can change anything without touching it.",
  "configurazione.prova.linked.date": "Created on {created} · refreshed on {refreshed}",
  "configurazione.prova.linked.campione": "with a sample of items",
  "configurazione.prova.linked.entra": "Enter the test environment",
  "configurazione.prova.linked.tornaPrincipale": "Back to the main one",
  "configurazione.prova.linked.ricrea": "Recreate the test environment",
  "configurazione.prova.linked.ricreaSpiega":
    "The test environment starts over from a fresh copy of the main one: changes not promoted and items created in it are lost.",
  "configurazione.prova.linked.ricreaConferma": "Yes, recreate it",
  "configurazione.prova.linked.ricreo": "Recreating…",

  "configurazione.prova.promuovi.title": "Promote to the main one",
  "configurazione.prova.promuovi.dallaProva":
    "Here is what you changed here compared to the starting copy. Choose what to bring to the main one.",
  "configurazione.prova.promuovi.dalPrincipale":
    "Here is what the test environment changed compared to the starting copy. To promote, choose what to bring to the main one.",
  "configurazione.prova.promuovi.nessuna": "No differences: the test environment is the same as the main one.",
  "configurazione.prova.promuovi.fatto": {
    one: "Promoted {count} object to the main one.",
    other: "Promoted {count} objects to the main one.",
  },
  "configurazione.prova.promuovi.bottone": { one: "Promote {count} object", other: "Promote {count} objects" },
  "configurazione.prova.promuovi.promuovo": "Promoting…",
  "configurazione.prova.promuovi.nota":
    "All or nothing: if an object is not valid in the main one, nothing changes. Processes become a new published version.",
  "configurazione.prova.promuovi.scegli": "Promote “{name}”",

  "configurazione.prova.kind.field": "Fields",
  "configurazione.prova.kind.type": "Types",
  "configurazione.prova.kind.process": "Processes",
  "configurazione.prova.kind.gate": "Release gates",
  "configurazione.prova.kind.body": "Governance bodies",
  "configurazione.prova.kind.catalog": "Requirement catalogs",
  "configurazione.prova.change.added": "added",
  "configurazione.prova.change.modified": "changed",
  "configurazione.prova.change.removed": "removed",
  "configurazione.prova.cosaCambia": "What changes",
  "configurazione.prova.conflitto":
    "The main one also changed after the copy: promoting replaces its version. Not preselected.",
  "configurazione.prova.nessunDettaglio": "No further detail.",
  "configurazione.prova.nelPrincipale": "In the main one",
  "configurazione.prova.nellaProva": "In the test environment",

  "configurazione.prova.sub.field": "Field “{name}”",
  "configurazione.prova.sub.option": "Option “{name}”",
  "configurazione.prova.sub.added": "added",
  "configurazione.prova.sub.removed": "removed",

  "configurazione.prova.attr.name": "Name",
  "configurazione.prova.attr.description": "Description",
  "configurazione.prova.attr.data_type": "Data type",
  "configurazione.prova.attr.multi": "Multiple values",
  "configurazione.prova.attr.settings": "Settings",
  "configurazione.prova.attr.aliases": "Aliases",
  "configurazione.prova.attr.help": "Help",
  "configurazione.prova.attr.default": "Default value",
  "configurazione.prova.attr.archived": "Archived",
  "configurazione.prova.attr.options": "Options",
  "configurazione.prova.attr.plural_name": "Plural name",
  "configurazione.prova.attr.icon": "Icon",
  "configurazione.prova.attr.color": "Color",
  "configurazione.prova.attr.portal": "Can be opened from the portal",
  "configurazione.prova.attr.labels": "Names in languages",
  "configurazione.prova.attr.fields": "Type fields",
  "configurazione.prova.attr.type": "Type",
  "configurazione.prova.attr.priority": "Priority",
  "configurazione.prova.attr.applies_when": "Applies when",
  "configurazione.prova.attr.mode": "Mode",
  "configurazione.prova.attr.rules": "Rules",
  "configurazione.prova.attr.override_enabled": "Waiver allowed",
  "configurazione.prova.attr.override_hours": "Waiver hours",
  "configurazione.prova.attr.kind": "Kind",
  "configurazione.prova.attr.approval_limit_cents": "Maximum authority",
  "configurazione.prova.attr.quorum": "Quorum",
  "configurazione.prova.attr.inline_decision": "Decision in line",
  "configurazione.prova.attr.definition": "Definition",
  "configurazione.prova.attr.required": "Required",
  "configurazione.prova.attr.ordinal": "Position",
  "configurazione.prova.attr.private": "Private",
  "configurazione.prova.attr.show_in_list": "Shown in the list",
  "configurazione.prova.attr.condition": "Condition",
  "configurazione.prova.attr.section": "Section",
  "configurazione.prova.attr.visible_when": "Visible when",
  "configurazione.prova.attr.required_from": "Required from",
  "configurazione.prova.attr.category": "Category",

  "configurazione.prova.storico.title": "Promotions made",
  "configurazione.prova.storico.vuoto": "No promotions yet.",
  "configurazione.prova.storico.riga": {
    one: "{date} · {who} · {count} object",
    other: "{date} · {who} · {count} objects",
  },
} satisfies Translation<typeof it>;
