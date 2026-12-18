// Ritocchi minori dalla verifica indipendente: accesso, continuità, report del tempo, revisione degli
// accessi, sostituto. Chiavi «lavoro.minori.».
import type { Source } from "../types";

export default {
  "work.minori.bia.senzaCapability":
    "Ci sono applicazioni critiche, ma non c'è nessuna capability: la BIA si fa sulle capability, quindi per ora non si può avviare. Crea prima le capability e collega le applicazioni.",
  "work.minori.bia.creaCapability": "Crea le capability in Architettura",

  "work.minori.tempo.senzaTariffa": "senza tariffa",
  "work.minori.tempo.parteSenzaTariffa": "+ {hours} senza tariffa",
  "work.minori.tempo.senzaTariffaAiuto":
    "Per {hours} non c'è una tariffa valida, quindi non hanno costo. Le tariffe si impostano in Finanza, scheda «Tariffe» (serve il permesso sulla finanza).",

  "work.minori.accessi.progressChiusa":
    "{done} di {total} decise da persone; {auto} non decise, chiuse con la regola della campagna",
  "work.minori.accessi.esitiChiusa":
    "{keep} confermate, {revoke} revocate; non decise: {autoKeep} mantenute e {autoRevoke} revocate alla chiusura; {open} revoche ancora da completare",
  "work.minori.accessi.bozzaTitolo": "Che cosa verrà rivisto",
  "work.minori.accessi.bozzaVoci": "Alla partenza si prepara una voce per ognuna di queste:",
  "work.minori.accessi.bozzaNessunaVoce": "Nessuna voce scelta: la campagna non ha niente da rivedere.",
  "work.minori.accessi.bozzaSoloRuoli": "Solo i ruoli: {roles}.",
  "work.minori.accessi.bozzaTuttiRuoli": "Tutti i ruoli.",
  "work.minori.accessi.bozzaSoloGruppi": "Solo i gruppi: {groups}.",
  "work.minori.accessi.bozzaTuttiGruppi": "Tutti i gruppi.",
  "work.minori.accessi.bozzaApplicazioni": {
    one: "Si rivedono i conti di {count} applicazione:",
    other: "Si rivedono i conti di {count} applicazioni:",
  },
  "work.minori.accessi.bozzaNessunaApp": "Nessuna applicazione scelta: la campagna non ha niente da rivedere.",
  "work.minori.accessi.bozzaRevisori": "Revisore predefinito: {name}.",
  "work.minori.accessi.bozzaRegola": "Le voci non decise alla chiusura: {rule}.",

  "work.minori.sostituti.fineData": "Il sostituto decide fino al {date}, compreso.",
  "work.minori.sostituti.scadenza":
    "Poi la sostituzione finisce da sola: il sostituto non vede più le tue approvazioni in «Da fare» e non può più decidere. Le approvazioni non hanno mai lasciato te, quindi non c'è niente da riprendere. Le decisioni che ha già preso restano valide e nella storia.",
  "work.minori.sostituti.scadenzaAltro":
    "Poi la sostituzione finisce da sola: il sostituto non vede più le approvazioni di {name} in «Da fare» e non può più decidere. Le approvazioni non hanno mai lasciato {name}. Le decisioni già prese restano valide e nella storia.",
  "work.minori.sostituti.fineRiga": "Decide fino al {date}, compreso",
  "work.minori.sostituti.fineRigaInCorso": "Finisce il {date} (compreso)",
} satisfies Source;
