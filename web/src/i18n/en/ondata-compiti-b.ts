// Task-based review, "Releases" theme (wave B): release list, "Plan a release", items added and
// removed by hand, where the release comes from, certification without permission or with missing
// data, actions in the gate reason row. Server: devsecops/plans.go; docs/rilasci.md.
import type { Translation } from "../types";
import type it from "../it/ondata-compiti-b";

export default {
  "ondata.rilasci.titolo": "Releases",
  "ondata.rilasci.titolo_pianificato": "{nome} (planned)",
  "ondata.rilasci.tutti": "All releases",
  "ondata.rilasci.pianifica": "Plan a release",
  "ondata.rilasci.elenco": "Release list",
  "ondata.rilasci.conteggio": { one: "{count} release", other: "{count} releases" },
  "ondata.rilasci.vuoto": "No release matches these filters. Releases come from the pipeline or are planned here.",
  "ondata.rilasci.troncato": "Showing the 200 most recent: narrow down with the filters.",
  "ondata.rilasci.ruolo.amministratore": "the organization administrator",

  "ondata.rilasci.chi.titolo": "Who creates a release, and where",
  "ondata.rilasci.chi.pipeline":
    'From the pipeline: when the release pipeline declares a deploy (with a token of the "Pipeline" role), the release shows up here on its own, with the items mentioned in the commit messages.',
  "ondata.rilasci.chi.pianificato":
    'From here: whoever has the "Release manager" role plans the release in advance, with the version, the application (or several applications of an asset), the change or request and the date, and adds items by hand. When the pipeline declares the same version, the release is attached to the planned one.',
  "ondata.rilasci.chi.senza_ruolo":
    'You don\'t have the "Release manager" role, so here you can only look. The role is granted by {nomi}.',

  "ondata.rilasci.filtro.change": "Change or request",
  "ondata.rilasci.filtro.change_esempio": "e.g. CHG0045120 or DEM-12",
  "ondata.rilasci.filtro.ambiente": "Environment",
  "ondata.rilasci.filtro.tutti": "All",
  "ondata.rilasci.filtro.stato": "Status",
  "ondata.rilasci.filtro.tutti_attivi": "All except cancelled",
  "ondata.rilasci.stato.planned": "Planned",
  "ondata.rilasci.stato.released": "Released",
  "ondata.rilasci.stato.production": "In production",
  "ondata.rilasci.stato.cancelled": "Cancelled",
  "ondata.rilasci.col.versione": "Version",
  "ondata.rilasci.col.applicazione": "Application or space",
  "ondata.rilasci.col.ambiente": "Environment",
  "ondata.rilasci.col.stato": "Status",
  "ondata.rilasci.col.data": "Date",
  "ondata.rilasci.col.change": "Change and request",
  "ondata.rilasci.col.a_mano": "Items by hand",
  "ondata.rilasci.previsto": "planned for {data}",
  "ondata.rilasci.senza_data": "no planned date",

  "ondata.rilasci.piano.aiuto":
    "Same shape as pipeline releases. You need the version and the application (or the team space); change, request and date go here. With only the request, the change number is its key.",
  "ondata.rilasci.piano.versione": "Name or version",
  "ondata.rilasci.piano.versione_esempio": "e.g. 2.4.0 or December release",
  "ondata.rilasci.piano.data": "Planned date",
  "ondata.rilasci.piano.applicazione": "Application",
  "ondata.rilasci.piano.cerca_applicazione": "Search the application by name…",
  "ondata.rilasci.piano.spazio": "Or the team space",
  "ondata.rilasci.piano.nessuna": "None",
  "ondata.rilasci.piano.nessuno": "None",
  "ondata.rilasci.piano.richiesta": "Linked request",
  "ondata.rilasci.piano.change": "Change number",
  "ondata.rilasci.piano.change_esempio": "e.g. CHG0045120 (optional)",
  "ondata.rilasci.piano.ambiente": "Environment",
  "ondata.rilasci.piano.ambiente_produzione": "Production (default)",
  "ondata.rilasci.piano.aggancio":
    "When the pipeline declares the same version in this environment, the release is attached to this one.",
  "ondata.rilasci.piano.conferma": "Plan",
  "ondata.rilasci.piano.in_corso": "Planning…",
  "ondata.rilasci.piano.serve_ambito": "Choose the application or the space.",

  "ondata.rilasci.pianificato_da": "Planned by {nome} on {quando}.",
  "ondata.rilasci.pianificato_il": "Planned on {quando}.",
  "ondata.rilasci.aggancio":
    "When the pipeline declares version {versione} in {ambiente}, the release is attached to this one and keeps the items added by hand.",
  "ondata.rilasci.annullato_da": "Cancelled by {nome} on {quando}: {motivo}",
  "ondata.rilasci.annulla": "Cancel the planned release",
  "ondata.rilasci.annulla_motivo": "Why you are cancelling it",
  "ondata.rilasci.annulla_conferma": "Cancel the release",
  "ondata.rilasci.note_pianificato": "Planned in {ambiente} for {data}.",

  "ondata.rilasci.provenienza.titolo": "Where it comes from",
  "ondata.rilasci.provenienza.pipeline": "Brought to {ambiente} by the pipeline on {data}.",
  "ondata.rilasci.provenienza.inviato_da": "It was sent to Regia with the token of {nome}.",
  "ondata.rilasci.provenienza.esecuzione": "Open the pipeline run",
  "ondata.rilasci.provenienza.pull_request": "Open the pull request",
  "ondata.rilasci.provenienza.change_esterno": "Open change {numero} in ServiceNow",
  "ondata.rilasci.provenienza.dichiarato":
    "Declared by the pipeline, not verified by Regia: requested by {richiesto}, approved by {approvato} on {quando}.",
  "ondata.rilasci.provenienza.senza_change": "The pipeline did not give a change.",
  "ondata.rilasci.provenienza.da_piano": "It had been planned by {nome}; it was attached on {quando}.",

  "ondata.rilasci.elementi.aggiungi": "Add items",
  "ondata.rilasci.elementi.senza_ruolo":
    'Items come in from the commits that mention their key. To add or remove them by hand you need the "Release manager" role: it is granted by {nomi}.',
  "ondata.rilasci.elementi.aiuto":
    "Search the item by name and write why it is part of the release: it stays written, with your name, in the release and in the audit log.",
  "ondata.rilasci.elementi.elemento": "Item",
  "ondata.rilasci.elementi.cerca": "Search by name or key…",
  "ondata.rilasci.elementi.motivo": "Why it is part of the release",
  "ondata.rilasci.elementi.motivo_esempio": "e.g. the commit did not mention the key",
  "ondata.rilasci.elementi.conferma": "Add",
  "ondata.rilasci.elementi.chiudi": "Close",
  "ondata.rilasci.elementi.aggiunto": "Added: {elemento}.",
  "ondata.rilasci.elementi.a_mano": 'added by hand by {nome} on {data}: "{motivo}"',
  "ondata.rilasci.elementi.togli": "Remove",
  "ondata.rilasci.elementi.togli_motivo": "Why you are removing it",
  "ondata.rilasci.elementi.togli_conferma": "Remove from the release",

  "ondata.rilasci.cert.manca_elementi": "no items in the release",
  "ondata.rilasci.cert.manca_richiesta": "no request linked to the change",
  "ondata.rilasci.cert.conferma_titolo": "Generate the certification like this?",
  "ondata.rilasci.cert.conferma_testo":
    "The generated version stays as it is, with its fingerprint: whoever reads it will see what is missing. You can first add the items from the release page or link the request above.",
  "ondata.rilasci.cert.genera_comunque": "Generate anyway",
  "ondata.rilasci.cert.senza_ruolo":
    'Generating the certification needs the "Release manager" role (or the DevSecOps configuration). The role is granted by {nomi}.',
  "ondata.rilasci.cert.a_mano": "added by hand by {nome}",

  "ondata.rilasci.gate.change_senza_richiesta": "Change {numero} has no request.",
  "ondata.rilasci.gate.pianifica": "Plan the release with the change",
  "ondata.rilasci.gate.apri_rilascio": "Open the release",
} satisfies Translation<typeof it>;
