import type { Translation } from "../types";
import type it from "../it/rilasci-pianificato";

export default {
  "rilasci.pianificato.a_mano": "Declared by hand by {nome} on {quando}: {motivo}",
  "rilasci.pianificato.note_a_mano": "Declared by hand by {nome} on {quando}, without a pipeline: {motivo}",
  "rilasci.pianificato.etichetta_a_mano": "Declared by hand",
  "rilasci.pianificato.provenienza_a_mano":
    "Recorded by hand in {ambiente}, released on {data}: it did not come from a pipeline.",
  "rilasci.pianificato.senza_change":
    "The change or request is missing: without it the gate does not know which change the release belongs to, and the certification cannot be generated.",
  "rilasci.pianificato.senza_change_a_mano": "No change given.",

  "rilasci.pianificato.passo.titolo": "Next step",
  "rilasci.pianificato.passo.change":
    "The change is missing: pick the change or the request of the release with “Choose the change”. Without it the gate does not know what authorises the release and the certification cannot be generated.",
  "rilasci.pianificato.passo.change_altri":
    "The change or request of the release is missing: whoever has the Release manager role picks it. To get the role, ask {nomi}.",
  "rilasci.pianificato.passo.scegli_change": "Choose the change",
  "rilasci.pianificato.passo.autorizza":
    "Change {numero} is not authorised yet (phase “{fase}”): {chi} takes it to authorisation. If the {ambiente} gate requires an authorised change, the release cannot go out without it.",
  "rilasci.pianificato.passo.chi_change_manager": "the change manager, {nomi},",
  "rilasci.pianificato.passo.il_change_manager": "the change manager",
  "rilasci.pianificato.passo.in_autorizzazione":
    "Change {numero} is being authorised: waiting for the decision of {chi}.",
  "rilasci.pianificato.passo.chi_approva": "whoever approves changes",
  "rilasci.pianificato.passo.manca":
    "The change still lacks {cosa}: fill them in on the change page, before asking for authorization.",
  "rilasci.pianificato.passo.manca.window": "the intervention window",
  "rilasci.pianificato.passo.manca.rollback": "the rollback strategy",
  "rilasci.pianificato.passo.apri_change": "Open change {numero}",
  "rilasci.pianificato.passo.pipeline":
    "Waiting for version {versione} in {ambiente}: the release moves on by itself when the pipeline declares it.",
  "rilasci.pianificato.passo.senza_pipeline":
    "If this application has no pipeline, record by hand that the version is out with “Record by hand”.",
  "rilasci.pianificato.passo.certifica": "The release has arrived: prepare the certification of change {numero}.",
  "rilasci.pianificato.passo.prepara": "Prepare the certification",

  "rilasci.pianificato.modifica.apri": "Edit",
  "rilasci.pianificato.modifica.aiuto":
    "Change the version, the planned date, the change or the request. The edit stays in the audit log.",
  "rilasci.pianificato.modifica.salva": "Save changes",

  "rilasci.pianificato.registra.apri": "Record by hand",
  "rilasci.pianificato.registra.aiuto":
    "You record that version {versione} went out in {ambiente} without a pipeline. It goes through the release gate as the pipeline would, and the release stays marked “declared by hand”, with your name and the reason.",
  "rilasci.pianificato.registra.avviso_pipeline": {
    one: "Careful: this application has already received {count} release from a pipeline (service {servizio}, the last on {data}). Recording by hand does not replace the pipeline: use it only if this version did not go through it.",
    other:
      "Careful: this application has already received {count} releases from a pipeline (service {servizio}, the last on {data}). Recording by hand does not replace the pipeline: use it only if this version did not go through it.",
  },
  "rilasci.pianificato.registra.quando": "Released on",
  "rilasci.pianificato.registra.servizio": "Service",
  "rilasci.pianificato.registra.scegli_servizio": "Choose the service",
  "rilasci.pianificato.registra.motivo": "Why you record it by hand",
  "rilasci.pianificato.registra.motivo_esempio":
    "E.g.: installed by hand by the supplier, the application has no pipeline",
  "rilasci.pianificato.registra.gate": "If the release gate is red, the recording is refused with the reasons.",
  "rilasci.pianificato.registra.conferma": "Record the release",
  "rilasci.pianificato.registra.in_corso": "Recording…",
  "rilasci.pianificato.registra.serve_app":
    "Recording it by hand needs the application: this release only gives the team space.",
} satisfies Translation<typeof it>;
