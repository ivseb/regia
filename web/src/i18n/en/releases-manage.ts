// Traduzione inglese di it/releases-manage.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/releases-manage";

export default {
  "releases.manage.titolo": "Releases",
  "releases.manage.titolo_pianificato": "{nome} (planned)",
  "releases.manage.tutti": "All releases",
  "releases.manage.pianifica": "Plan a release",
  "releases.manage.elenco": "Release list",
  "releases.manage.conteggio": { one: "{count} release", other: "{count} releases" },
  "releases.manage.vuoto": "No release matches these filters. Releases come from the pipeline or are planned here.",
  "releases.manage.troncato": "Showing the 200 most recent: narrow down with the filters.",
  "releases.manage.ruolo.amministratore": "the organization administrator",

  "releases.manage.chi.titolo": "Who creates a release, and where",
  "releases.manage.chi.pipeline":
    'From the pipeline: when the release pipeline declares a deploy (with a token of the "Pipeline" role), the release shows up here on its own, with the items mentioned in the commit messages.',
  "releases.manage.chi.pianificato":
    'From here: whoever has the "Release manager" role plans the release in advance, with the version, the application (or several applications of an asset), the change or request and the date, and adds items by hand. When the pipeline declares the same version, the release is attached to the planned one.',
  "releases.manage.chi.senza_ruolo":
    'You don\'t have the "Release manager" role, so here you can only look. The role is granted by {nomi}.',

  "releases.manage.filtro.change": "Change or request",
  "releases.manage.filtro.change_esempio": "e.g. CHG0045120 or DEM-12",
  "releases.manage.filtro.ambiente": "Environment",
  "releases.manage.filtro.tutti": "All",
  "releases.manage.filtro.stato": "Status",
  "releases.manage.filtro.tutti_attivi": "All except cancelled",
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
  "releases.manage.senza_data": "no planned date",

  "releases.manage.piano.aiuto":
    "Same shape as pipeline releases. You need the version and the application (or the team space); change, request and date go here. With only the request, the change number is its key.",
  "releases.manage.piano.versione": "Name or version",
  "releases.manage.piano.versione_esempio": "e.g. 2.4.0 or December release",
  "releases.manage.piano.data": "Planned date",
  "releases.manage.piano.applicazione": "Application",
  "releases.manage.piano.cerca_applicazione": "Search the application by name…",
  "releases.manage.piano.spazio": "Or the team space",
  "releases.manage.piano.nessuna": "None",
  "releases.manage.piano.nessuno": "None",
  "releases.manage.piano.richiesta": "Linked request",
  "releases.manage.piano.change": "Change number",
  "releases.manage.piano.change_esempio": "e.g. CHG0045120 (optional)",
  "releases.manage.piano.ambiente": "Environment",
  "releases.manage.piano.ambiente_produzione": "Production (default)",
  "releases.manage.piano.aggancio":
    "When the pipeline declares the same version in this environment, the release is attached to this one.",
  "releases.manage.piano.conferma": "Plan",
  "releases.manage.piano.in_corso": "Planning…",
  "releases.manage.piano.serve_ambito": "Choose the application or the space.",

  "releases.manage.pianificato_da": "Planned by {nome} on {quando}.",
  "releases.manage.pianificato_il": "Planned on {quando}.",
  "releases.manage.aggancio":
    "When the pipeline declares version {versione} in {ambiente}, the release is attached to this one and keeps the items added by hand.",
  "releases.manage.annullato_da": "Cancelled by {nome} on {quando}: {motivo}",
  "releases.manage.annulla": "Cancel the planned release",
  "releases.manage.annulla_motivo": "Why you are cancelling it",
  "releases.manage.annulla_conferma": "Cancel the release",
  "releases.manage.note_pianificato": "Planned in {ambiente} for {data}.",

  "releases.manage.provenienza.titolo": "Where it comes from",
  "releases.manage.provenienza.pipeline": "Brought to {ambiente} by the pipeline on {data}.",
  "releases.manage.provenienza.inviato_da": "It was sent to Regia with the token of {nome}.",
  "releases.manage.provenienza.esecuzione": "Open the pipeline run",
  "releases.manage.provenienza.pull_request": "Open the pull request",
  "releases.manage.provenienza.change_esterno": "Open change {numero} in ServiceNow",
  "releases.manage.provenienza.dichiarato":
    "Declared by the pipeline, not verified by Regia: requested by {richiesto}, approved by {approvato} on {quando}.",
  "releases.manage.provenienza.senza_change": "The pipeline did not give a change.",
  "releases.manage.provenienza.da_piano": "It had been planned by {nome}; it was attached on {quando}.",

  "releases.manage.elementi.aggiungi": "Add items",
  "releases.manage.elementi.senza_ruolo":
    'Items come in from the commits that mention their key. To add or remove them by hand you need the "Release manager" role: it is granted by {nomi}.',
  "releases.manage.elementi.aiuto":
    "Search the item by name and write why it is part of the release: it stays written, with your name, in the release and in the audit log.",
  "releases.manage.elementi.elemento": "Item",
  "releases.manage.elementi.cerca": "Search by name or key…",
  "releases.manage.elementi.motivo": "Why it is part of the release",
  "releases.manage.elementi.motivo_esempio": "e.g. the commit did not mention the key",
  "releases.manage.elementi.conferma": "Add",
  "releases.manage.elementi.chiudi": "Close",
  "releases.manage.elementi.aggiunto": "Added: {elemento}.",
  "releases.manage.elementi.a_mano": 'added by hand by {nome} on {data}: "{motivo}"',
  "releases.manage.elementi.togli": "Remove",
  "releases.manage.elementi.togli_motivo": "Why you are removing it",
  "releases.manage.elementi.togli_conferma": "Remove from the release",

  "releases.manage.cert.manca_elementi": "no items in the release",
  "releases.manage.cert.manca_richiesta": "no request linked to the change",
  "releases.manage.cert.conferma_titolo": "Generate the certification like this?",
  "releases.manage.cert.conferma_testo":
    "The generated version stays as it is, with its fingerprint: whoever reads it will see what is missing. You can first add the items from the release page or link the request above.",
  "releases.manage.cert.genera_comunque": "Generate anyway",
  "releases.manage.cert.senza_ruolo":
    'Generating the certification needs the "Release manager" role (or the DevSecOps configuration). The role is granted by {nomi}.',
  "releases.manage.cert.a_mano": "added by hand by {nome}",

  "releases.manage.gate.change_senza_richiesta": "Change {numero} has no request.",
  "releases.manage.gate.pianifica": "Plan the release with the change",
  "releases.manage.gate.apri_rilascio": "Open the release",

  "releases.noChangeLinked.nessuna": "No request",
} satisfies Translation<typeof it>;
