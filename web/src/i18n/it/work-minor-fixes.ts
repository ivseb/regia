// Ritocchi minori dalla verifica indipendente: accesso, continuità, report del tempo, revisione degli
// accessi, sostituto. Chiavi «lavoro.minori.».
import type { Source } from "../types";

export default {
  "work.minori.bia.noCapability":
    "Ci sono applicazioni critiche, ma non c'è nessuna capability: la BIA si fa sulle capability, quindi per ora non si può avviare. Crea prima le capability e collega le applicazioni.",
  "work.minori.bia.creaCapability": "Crea le capability in Architettura",

  "work.minori.tempo.noRate": "senza tariffa",
  "work.minori.tempo.partWithoutRate": "+ {hours} senza tariffa",
  "work.minori.tempo.noRateHelp":
    "Per {hours} non c'è una tariffa valida, quindi non hanno costo. Le tariffe si impostano in Finanza, scheda «Tariffe» (serve il permesso sulla finanza).",

  "work.minori.logins.progressClosed":
    "{done} di {total} decise da persone; {auto} non decise, chiuse con la regola della campagna",
  "work.minori.logins.outcomesClosed":
    "{keep} confermate, {revoke} revocate; non decise: {autoKeep} mantenute e {autoRevoke} revocate alla chiusura; {open} revoche ancora da completare",
  "work.minori.logins.draftTitle": "Che cosa verrà rivisto",
  "work.minori.logins.draftEntries": "Alla partenza si prepara una voce per ognuna di queste:",
  "work.minori.logins.draftNoEntry": "Nessuna voce scelta: la campagna non ha niente da rivedere.",
  "work.minori.logins.draftRolesOnly": "Solo i ruoli: {roles}.",
  "work.minori.logins.draftAllRoles": "Tutti i ruoli.",
  "work.minori.logins.draftGroupsOnly": "Solo i gruppi: {groups}.",
  "work.minori.logins.draftAllGroups": "Tutti i gruppi.",
  "work.minori.logins.draftApplications": {
    one: "Si rivedono i conti di {count} applicazione:",
    other: "Si rivedono i conti di {count} applicazioni:",
  },
  "work.minori.logins.draftNoApp": "Nessuna applicazione scelta: la campagna non ha niente da rivedere.",
  "work.minori.logins.draftReviewers": "Revisore predefinito: {name}.",
  "work.minori.logins.draftRule": "Le voci non decise alla chiusura: {rule}.",

  "work.minori.sostituti.fineData": "Il sostituto decide fino al {date}, compreso.",
  "work.minori.sostituti.scadenza":
    "Poi la sostituzione finisce da sola: il sostituto non vede più le tue approvazioni in «Da fare» e non può più decidere. Le approvazioni non hanno mai lasciato te, quindi non c'è niente da riprendere. Le decisioni che ha già preso restano valide e nella storia.",
  "work.minori.sostituti.deadlineOther":
    "Poi la sostituzione finisce da sola: il sostituto non vede più le approvazioni di {name} in «Da fare» e non può più decidere. Le approvazioni non hanno mai lasciato {name}. Le decisioni già prese restano valide e nella storia.",
  "work.minori.sostituti.endOfRow": "Decide fino al {date}, compreso",
  "work.minori.sostituti.endOfRowInProgress": "Finisce il {date} (compreso)",
} satisfies Source;
