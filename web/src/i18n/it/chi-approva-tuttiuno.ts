// «Chi approva»: «devono firmare tutti» / «ne basta uno» (K1), gruppi e passi senza nessuno (K9). Valutazione di usabilità, 10/12/2026.
import type { Source } from "../types";

export default {
  "chi.approva.modo.titolo": "Chi deve firmare",
  "chi.approva.modo.tutti": "Devono firmare tutti",
  "chi.approva.modo.uno": "Ne basta uno",
  "chi.approva.modo.fraTutti": "Devono firmare tutti: {names}",
  "chi.approva.modo.fraTuttiRuolo": "Devono firmare tutte le persone con questo ruolo",
  "chi.approva.modo.fraUnoRuolo": "Ne basta una fra le persone con questo ruolo",
  "chi.approva.modo.fraUno": "Ne basta uno fra: {names}",
  "chi.approva.gruppo.gruppi": "Gruppi",
  "chi.approva.cambia.modoTutti": "Passo {n} ({names}): ora devono firmare tutti.",
  "chi.approva.cambia.modoUno": "Passo {n} ({names}): ora ne basta uno.",
  "chi.approva.cambia.passoVuoto.group": {
    one: "Il passo {n} ({name}) non ha nessuno su {count} elemento aperto: aggiungi persone al gruppo o scegli un altro approvatore.",
    other:
      "Il passo {n} ({name}) non ha nessuno su {count} elementi aperti: aggiungi persone al gruppo o scegli un altro approvatore.",
  },
  "chi.approva.cambia.passoVuoto.body": {
    one: "Il passo {n} ({name}) non ha nessuno su {count} elemento aperto: l'organo non ha membri con diritto di voto.",
    other:
      "Il passo {n} ({name}) non ha nessuno su {count} elementi aperti: l'organo non ha membri con diritto di voto.",
  },
  "chi.approva.cambia.passoVuoto.member": {
    one: "Il passo {n} ({name}) non ha nessuno su {count} elemento aperto: la persona non è più attiva.",
    other: "Il passo {n} ({name}) non ha nessuno su {count} elementi aperti: la persona non è più attiva.",
  },
  "chi.approva.cambia.vaiA": "Vai a sistemarlo",
  "chi.approva.cambia.pubblicaComunque": "Pubblica lo stesso",
} satisfies Source;
