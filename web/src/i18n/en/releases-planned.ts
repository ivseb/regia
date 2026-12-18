// Traduzione inglese di it/releases-planned.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/releases-planned";

export default {
  "releases.pianificato.a_mano": "Declared by hand by {nome} on {quando}: {motivo}",
  "releases.pianificato.note_a_mano": "Declared by hand by {nome} on {quando}, without a pipeline: {motivo}",
  "releases.pianificato.etichetta_a_mano": "Declared by hand",
  "releases.pianificato.provenienza_a_mano":
    "Recorded by hand in {ambiente}, released on {data}: it did not come from a pipeline.",
  "releases.pianificato.senza_change":
    "The change or request is missing: without it the gate does not know which change the release belongs to, and the certification cannot be generated.",
  "releases.pianificato.senza_change_a_mano": "No change given.",

  "releases.pianificato.passo.titolo": "Next step",
  "releases.pianificato.passo.change":
    "The change is missing: pick the change or the request of the release with “Choose the change”. Without it the gate does not know what authorises the release and the certification cannot be generated.",
  "releases.pianificato.passo.change_altri":
    "The change or request of the release is missing: whoever has the Release manager role picks it. To get the role, ask {nomi}.",
  "releases.pianificato.passo.scegli_change": "Choose the change",
  "releases.pianificato.passo.autorizza":
    "Change {numero} is not authorised yet (phase “{fase}”): {chi} takes it to authorisation. If the {ambiente} gate requires an authorised change, the release cannot go out without it.",
  "releases.pianificato.passo.chi_change_manager": "the change manager, {nomi},",
  "releases.pianificato.passo.il_change_manager": "the change manager",
  "releases.pianificato.passo.in_autorizzazione":
    "Change {numero} is being authorised: waiting for the decision of {chi}.",
  "releases.pianificato.passo.chi_approva": "whoever approves changes",
  "releases.pianificato.passo.manca":
    "The change still lacks {cosa}: fill them in on the change page, before asking for authorization.",
  "releases.pianificato.passo.manca.window": "the intervention window",
  "releases.pianificato.passo.manca.rollback": "the rollback strategy",
  "releases.pianificato.passo.apri_change": "Open change {numero}",
  "releases.pianificato.passo.pipeline":
    "Waiting for version {versione} in {ambiente}: the release moves on by itself when the pipeline declares it.",
  "releases.pianificato.passo.senza_pipeline":
    "If this application has no pipeline, record by hand that the version is out with “Record by hand”.",
  "releases.pianificato.passo.certifica": "The release has arrived: prepare the certification of change {numero}.",
  "releases.pianificato.passo.prepara": "Prepare the certification",

  "releases.pianificato.modifica.apri": "Edit",
  "releases.pianificato.modifica.aiuto":
    "Change the version, the planned date, the change or the request. The edit stays in the audit log.",
  "releases.pianificato.modifica.salva": "Save changes",

  "releases.pianificato.registra.apri": "Record by hand",
  "releases.pianificato.registra.aiuto":
    "You record that version {versione} went out in {ambiente} without a pipeline. It goes through the release gate as the pipeline would, and the release stays marked “declared by hand”, with your name and the reason.",
  "releases.pianificato.registra.avviso_pipeline": {
    one: "Careful: this application has already received {count} release from a pipeline (service {servizio}, the last on {data}). Recording by hand does not replace the pipeline: use it only if this version did not go through it.",
    other:
      "Careful: this application has already received {count} releases from a pipeline (service {servizio}, the last on {data}). Recording by hand does not replace the pipeline: use it only if this version did not go through it.",
  },
  "releases.pianificato.registra.quando": "Released on",
  "releases.pianificato.registra.servizio": "Service",
  "releases.pianificato.registra.scegli_servizio": "Choose the service",
  "releases.pianificato.registra.motivo": "Why you record it by hand",
  "releases.pianificato.registra.motivo_esempio":
    "E.g.: installed by hand by the supplier, the application has no pipeline",
  "releases.pianificato.registra.gate": "If the release gate is red, the recording is refused with the reasons.",
  "releases.pianificato.registra.conferma": "Record the release",
  "releases.pianificato.registra.in_corso": "Recording…",
  "releases.pianificato.registra.serve_app":
    "Recording it by hand needs the application: this release only gives the team space.",
} satisfies Translation<typeof it>;
