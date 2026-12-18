// Traduzione inglese di it/releases-manage.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/releases-manage";

export default {
  "releases.manage.titolo": "Releases",
  "releases.manage.planned_title": "{nome} (planned)",
  "releases.manage.tutti": "All releases",
  "releases.manage.plan": "Plan a release",
  "releases.manage.elenco": "Release list",
  "releases.manage.count": { one: "{count} release", other: "{count} releases" },
  "releases.manage.vuoto": "No release matches these filters. Releases come from the pipeline or are planned here.",
  "releases.manage.truncated": "Showing the 200 most recent: narrow down with the filters.",
  "releases.manage.ruolo.amministratore": "the organization administrator",

  "releases.manage.chi.titolo": "Who creates a release, and where",
  "releases.manage.chi.pipeline":
    'From the pipeline: when the release pipeline declares a deploy (with a token of the "Pipeline" role), the release shows up here on its own, with the items mentioned in the commit messages.',
  "releases.manage.chi.pianificato":
    'From here: whoever has the "Release manager" role plans the release in advance, with the version, the application (or several applications of an asset), the change or request and the date, and adds items by hand. When the pipeline declares the same version, the release is attached to the planned one.',
  "releases.manage.chi.no_role":
    'You don\'t have the "Release manager" role, so here you can only look. The role is granted by {nomi}.',

  "releases.manage.filtro.change": "Change or request",
  "releases.manage.filtro.change_example": "e.g. CHG0045120 or DEM-12",
  "releases.manage.filtro.ambiente": "Environment",
  "releases.manage.filtro.tutti": "All",
  "releases.manage.filtro.stato": "Status",
  "releases.manage.filtro.all_active": "All except cancelled",
  "releases.manage.stato.planned": "Planned",
  "releases.manage.stato.released": "Released",
  "releases.manage.stato.production": "In production",
  "releases.manage.stato.cancelled": "Cancelled",
  "releases.manage.col.versione": "Version",
  "releases.manage.col.applicazione": "Application or space",
  "releases.manage.col.ambiente": "Environment",
  "releases.manage.col.stato": "Status",
  "releases.manage.col.data": "Date",
  "releases.manage.col.change": "Change and request",
  "releases.manage.col.a_mano": "Items by hand",
  "releases.manage.previsto": "planned for {data}",
  "releases.manage.no_date": "no planned date",

  "releases.manage.piano.aiuto":
    "Same shape as pipeline releases. You need the version and the application (or the team space); change, request and date go here. With only the request, the change number is its key.",
  "releases.manage.piano.versione": "Name or version",
  "releases.manage.piano.version_example": "e.g. 2.4.0 or December release",
  "releases.manage.piano.data": "Planned date",
  "releases.manage.piano.applicazione": "Application",
  "releases.manage.piano.search_application": "Search the application by name…",
  "releases.manage.piano.spazio": "Or the team space",
  "releases.manage.piano.nessuna": "None",
  "releases.manage.piano.nessuno": "None",
  "releases.manage.piano.richiesta": "Linked request",
  "releases.manage.piano.change": "Change number",
  "releases.manage.piano.change_example": "e.g. CHG0045120 (optional)",
  "releases.manage.piano.ambiente": "Environment",
  "releases.manage.piano.production_environment": "Production (default)",
  "releases.manage.piano.hook":
    "When the pipeline declares the same version in this environment, the release is attached to this one.",
  "releases.manage.piano.conferma": "Plan",
  "releases.manage.piano.in_progress": "Planning…",
  "releases.manage.piano.scope_needed": "Choose the application or the space.",

  "releases.manage.planned_by": "Planned by {nome} on {quando}.",
  "releases.manage.planned_on": "Planned on {quando}.",
  "releases.manage.hook":
    "When the pipeline declares version {versione} in {ambiente}, the release is attached to this one and keeps the items added by hand.",
  "releases.manage.cancelled_by": "Cancelled by {nome} on {quando}: {motivo}",
  "releases.manage.annulla": "Cancel the planned release",
  "releases.manage.cancel_reason": "Why you are cancelling it",
  "releases.manage.cancel_confirm": "Cancel the release",
  "releases.manage.notes_planned": "Planned in {ambiente} for {data}.",

  "releases.manage.source.titolo": "Where it comes from",
  "releases.manage.source.pipeline": "Brought to {ambiente} by the pipeline on {data}.",
  "releases.manage.source.sent_by": "It was sent to Regia with the token of {nome}.",
  "releases.manage.source.esecuzione": "Open the pipeline run",
  "releases.manage.source.pull_request": "Open the pull request",
  "releases.manage.source.change_external": "Open change {numero} in ServiceNow",
  "releases.manage.source.stated":
    "Declared by the pipeline, not verified by Regia: requested by {richiesto}, approved by {approvato} on {quando}.",
  "releases.manage.source.no_change": "The pipeline did not give a change.",
  "releases.manage.source.da_piano": "It had been planned by {nome}; it was attached on {quando}.",

  "releases.manage.elementi.add": "Add items",
  "releases.manage.elementi.no_role":
    'Items come in from the commits that mention their key. To add or remove them by hand you need the "Release manager" role: it is granted by {nomi}.',
  "releases.manage.elementi.aiuto":
    "Search the item by name and write why it is part of the release: it stays written, with your name, in the release and in the audit log.",
  "releases.manage.elementi.elemento": "Item",
  "releases.manage.elementi.cerca": "Search by name or key…",
  "releases.manage.elementi.motivo": "Why it is part of the release",
  "releases.manage.elementi.reason_example": "e.g. the commit did not mention the key",
  "releases.manage.elementi.conferma": "Add",
  "releases.manage.elementi.close": "Close",
  "releases.manage.elementi.added_m": "Added: {elemento}.",
  "releases.manage.elementi.a_mano": 'added by hand by {nome} on {data}: "{motivo}"',
  "releases.manage.elementi.drop": "Remove",
  "releases.manage.elementi.drop_reason": "Why you are removing it",
  "releases.manage.elementi.drop_confirm": "Remove from the release",

  "releases.manage.cert.missing_elements": "no items in the release",
  "releases.manage.cert.missing_request": "no request linked to the change",
  "releases.manage.cert.confirm_title": "Generate the certification like this?",
  "releases.manage.cert.confirm_text":
    "The generated version stays as it is, with its fingerprint: whoever reads it will see what is missing. You can first add the items from the release page or link the request above.",
  "releases.manage.cert.generate_anyway": "Generate anyway",
  "releases.manage.cert.no_role":
    'Generating the certification needs the "Release manager" role (or the DevSecOps configuration). The role is granted by {nomi}.',
  "releases.manage.cert.a_mano": "added by hand by {nome}",

  "releases.manage.gate.change_without_request": "Change {numero} has no request.",
  "releases.manage.gate.plan": "Plan the release with the change",
  "releases.manage.gate.open_release": "Open the release",

  "releases.noChangeLinked.nessuna": "No request",
} satisfies Translation<typeof it>;
