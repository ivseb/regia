// «Chi approva»: «devono firmare tutti» / «ne basta uno», gruppi e passi senza nessuno. Valutazione di usabilità, 10/12/2026.
import type { Source } from "../types";

export default {
  "whoApproves.approva.modo.titolo": "Chi deve firmare",
  "whoApproves.approva.modo.tutti": "Devono firmare tutti",
  "whoApproves.approva.modo.uno": "Ne basta uno",
  "whoApproves.approva.modo.fraTutti": "Devono firmare tutti: {names}",
  "whoApproves.approva.modo.fraTuttiRuolo": "Devono firmare tutte le persone con questo ruolo",
  "whoApproves.approva.modo.fraUnoRuolo": "Ne basta una fra le persone con questo ruolo",
  "whoApproves.approva.modo.fraUno": "Ne basta uno fra: {names}",
  "whoApproves.approva.gruppo.gruppi": "Gruppi",
  "whoApproves.approva.cambia.modoTutti": "Passo {n} ({names}): ora devono firmare tutti.",
  "whoApproves.approva.cambia.modoUno": "Passo {n} ({names}): ora ne basta uno.",
  "whoApproves.approva.cambia.passoVuoto.group": {
    one: "Il passo {n} ({name}) non ha nessuno su {count} elemento aperto: aggiungi persone al gruppo o scegli un altro approvatore.",
    other:
      "Il passo {n} ({name}) non ha nessuno su {count} elementi aperti: aggiungi persone al gruppo o scegli un altro approvatore.",
  },
  "whoApproves.approva.cambia.passoVuoto.body": {
    one: "Il passo {n} ({name}) non ha nessuno su {count} elemento aperto: l'organo non ha membri con diritto di voto.",
    other:
      "Il passo {n} ({name}) non ha nessuno su {count} elementi aperti: l'organo non ha membri con diritto di voto.",
  },
  "whoApproves.approva.cambia.passoVuoto.member": {
    one: "Il passo {n} ({name}) non ha nessuno su {count} elemento aperto: la persona non è più attiva.",
    other: "Il passo {n} ({name}) non ha nessuno su {count} elementi aperti: la persona non è più attiva.",
  },
  "whoApproves.approva.cambia.vaiA": "Vai a sistemarlo",
  "whoApproves.approva.cambia.pubblicaComunque": "Pubblica lo stesso",
} satisfies Source;
