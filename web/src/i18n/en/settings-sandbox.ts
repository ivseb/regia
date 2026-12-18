// Traduzione inglese di it/settings-sandbox.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-sandbox";

export default {
  "settings.prova.path": "configuration / test environment",
  "settings.prova.title": "Test environment",
  "settings.prova.nav": "Test environment",
  "settings.prova.intro":
    "Before changing the processes, types, fields and release gates in use, try them in a test environment: a separate copy of the configuration. When it works, promote to the main one only what you choose.",

  "settings.prova.scope.title": "What is copied and what is promoted",
  "settings.prova.scope.copia": "Copied:",
  "settings.prova.scope.copiaTesto":
    "types, fields and options, spaces, published processes, release gates, governance bodies, evaluation types, requirement catalogs and module settings. On request, also a small sample of items with generic titles and no texts, values or people.",
  "settings.prova.scope.promuovi": "Promoted:",
  "settings.prova.scope.promuoviTesto":
    "fields (with options), types (with their fields), processes (as a new published version: requests already started stay on theirs, move them from the Processes page), release gates, governance bodies and requirement catalogs. Every promotion goes into the audit log of both environments.",
  "settings.prova.scope.no": "Neither copied nor promoted:",
  "settings.prova.scope.noTesto":
    "people, roles and permissions, real data and documents, amounts and budgets, control applicability and effectiveness rules, integrations and tokens.",

  "settings.prova.none.title": "You do not have a test environment yet",
  "settings.prova.none.text":
    "Creating it sets up a test organization linked to this one, of which you are the administrator. You find it in the organization menu; a bar at the top always reminds you where you are.",
  "settings.prova.none.sample": "Include an anonymized sample of items",
  "settings.prova.none.sampleHelp": "A few items per type, with a generic title and no texts, field values or people.",
  "settings.prova.none.create": "Create the test environment",
  "settings.prova.none.creating": "Creating the test environment…",

  "settings.prova.linked.title": "Linked test environment",
  "settings.prova.linked.inProva": "You are in the test environment",
  "settings.prova.linked.prova": "The test environment is “{name}”.",
  "settings.prova.linked.principale": "The main one is “{name}”. Here you can change anything without touching it.",
  "settings.prova.linked.date": "Created on {created} · refreshed on {refreshed}",
  "settings.prova.linked.campione": "with a sample of items",
  "settings.prova.linked.entra": "Enter the test environment",
  "settings.prova.linked.tornaPrincipale": "Back to the main one",
  "settings.prova.linked.ricrea": "Recreate the test environment",
  "settings.prova.linked.ricreaSpiega":
    "The test environment starts over from a fresh copy of the main one: changes not promoted and items created in it are lost.",
  "settings.prova.linked.ricreaConferma": "Yes, recreate it",
  "settings.prova.linked.ricreo": "Recreating…",

  "settings.prova.promuovi.title": "Promote to the main one",
  "settings.prova.promuovi.dallaProva":
    "Here is what you changed here compared to the starting copy. Choose what to bring to the main one.",
  "settings.prova.promuovi.dalPrincipale":
    "Here is what the test environment changed compared to the starting copy. To promote, choose what to bring to the main one.",
  "settings.prova.promuovi.nessuna": "No differences: the test environment is the same as the main one.",
  "settings.prova.promuovi.fatto": {
    one: "Promoted {count} object to the main one.",
    other: "Promoted {count} objects to the main one.",
  },
  "settings.prova.promuovi.bottone": { one: "Promote {count} object", other: "Promote {count} objects" },
  "settings.prova.promuovi.promuovo": "Promoting…",
  "settings.prova.promuovi.nota":
    "All or nothing: if an object is not valid in the main one, nothing changes. Processes become a new published version.",
  "settings.prova.promuovi.scegli": "Promote “{name}”",

  "settings.prova.kind.field": "Fields",
  "settings.prova.kind.type": "Types",
  "settings.prova.kind.process": "Processes",
  "settings.prova.kind.gate": "Release gates",
  "settings.prova.kind.body": "Governance bodies",
  "settings.prova.kind.catalog": "Requirement catalogs",
  "settings.prova.change.added": "added",
  "settings.prova.change.modified": "changed",
  "settings.prova.change.removed": "removed",
  "settings.prova.cosaCambia": "What changes",
  "settings.prova.conflitto":
    "The main one also changed after the copy: promoting replaces its version. Not preselected.",
  "settings.prova.nessunDettaglio": "No further detail.",
  "settings.prova.nelPrincipale": "In the main one",
  "settings.prova.nellaProva": "In the test environment",

  "settings.prova.sub.field": "Field “{name}”",
  "settings.prova.sub.option": "Option “{name}”",
  "settings.prova.sub.added": "added",
  "settings.prova.sub.removed": "removed",

  "settings.prova.attr.name": "Name",
  "settings.prova.attr.description": "Description",
  "settings.prova.attr.data_type": "Data type",
  "settings.prova.attr.multi": "Multiple values",
  "settings.prova.attr.settings": "Settings",
  "settings.prova.attr.aliases": "Aliases",
  "settings.prova.attr.help": "Help",
  "settings.prova.attr.default": "Default value",
  "settings.prova.attr.archived": "Archived",
  "settings.prova.attr.options": "Options",
  "settings.prova.attr.plural_name": "Plural name",
  "settings.prova.attr.icon": "Icon",
  "settings.prova.attr.color": "Color",
  "settings.prova.attr.portal": "Can be opened from the portal",
  "settings.prova.attr.labels": "Names in languages",
  "settings.prova.attr.fields": "Type fields",
  "settings.prova.attr.type": "Type",
  "settings.prova.attr.priority": "Priority",
  "settings.prova.attr.applies_when": "Applies when",
  "settings.prova.attr.mode": "Mode",
  "settings.prova.attr.rules": "Rules",
  "settings.prova.attr.override_enabled": "Waiver allowed",
  "settings.prova.attr.override_hours": "Waiver hours",
  "settings.prova.attr.kind": "Kind",
  "settings.prova.attr.approval_limit_cents": "Maximum authority",
  "settings.prova.attr.quorum": "Quorum",
  "settings.prova.attr.inline_decision": "Decision in line",
  "settings.prova.attr.definition": "Definition",
  "settings.prova.attr.required": "Required",
  "settings.prova.attr.ordinal": "Position",
  "settings.prova.attr.private": "Private",
  "settings.prova.attr.show_in_list": "Shown in the list",
  "settings.prova.attr.condition": "Condition",
  "settings.prova.attr.section": "Section",
  "settings.prova.attr.visible_when": "Visible when",
  "settings.prova.attr.required_from": "Required from",
  "settings.prova.attr.category": "Category",

  "settings.prova.storico.title": "Promotions made",
  "settings.prova.storico.vuoto": "No promotions yet.",
  "settings.prova.storico.riga": {
    one: "{date} · {who} · {count} object",
    other: "{date} · {who} · {count} objects",
  },
} satisfies Translation<typeof it>;
