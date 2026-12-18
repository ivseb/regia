// Ritocchi minori dalla verifica indipendente: accesso, continuità, report del tempo, revisione degli
// accessi, sostituto. Chiavi «lavoro.minori.».
import type { Source } from "../types";

export default {
  "lavoro.minori.bia.senzaCapability":
    "Ci sono applicazioni critiche, ma non c'è nessuna capability: la BIA si fa sulle capability, quindi per ora non si può avviare. Crea prima le capability e collega le applicazioni.",
  "lavoro.minori.bia.creaCapability": "Crea le capability in Architettura",

  "lavoro.minori.tempo.senzaTariffa": "senza tariffa",
  "lavoro.minori.tempo.parteSenzaTariffa": "+ {hours} senza tariffa",
  "lavoro.minori.tempo.senzaTariffaAiuto":
    "Per {hours} non c'è una tariffa valida, quindi non hanno costo. Le tariffe si impostano in Finanza, scheda «Tariffe» (serve il permesso sulla finanza).",

  "lavoro.minori.accessi.progressChiusa":
    "{done} di {total} decise da persone; {auto} non decise, chiuse con la regola della campagna",
  "lavoro.minori.accessi.esitiChiusa":
    "{keep} confermate, {revoke} revocate; non decise: {autoKeep} mantenute e {autoRevoke} revocate alla chiusura; {open} revoche ancora da completare",
  "lavoro.minori.accessi.bozzaTitolo": "Che cosa verrà rivisto",
  "lavoro.minori.accessi.bozzaVoci": "Alla partenza si prepara una voce per ognuna di queste:",
  "lavoro.minori.accessi.bozzaNessunaVoce": "Nessuna voce scelta: la campagna non ha niente da rivedere.",
  "lavoro.minori.accessi.bozzaSoloRuoli": "Solo i ruoli: {roles}.",
  "lavoro.minori.accessi.bozzaTuttiRuoli": "Tutti i ruoli.",
  "lavoro.minori.accessi.bozzaSoloGruppi": "Solo i gruppi: {groups}.",
  "lavoro.minori.accessi.bozzaTuttiGruppi": "Tutti i gruppi.",
  "lavoro.minori.accessi.bozzaApplicazioni": {
    one: "Si rivedono i conti di {count} applicazione:",
    other: "Si rivedono i conti di {count} applicazioni:",
  },
  "lavoro.minori.accessi.bozzaNessunaApp": "Nessuna applicazione scelta: la campagna non ha niente da rivedere.",
  "lavoro.minori.accessi.bozzaRevisori": "Revisore predefinito: {name}.",
  "lavoro.minori.accessi.bozzaRegola": "Le voci non decise alla chiusura: {rule}.",

  "lavoro.minori.sostituti.fineData": "Il sostituto decide fino al {date}, compreso.",
  "lavoro.minori.sostituti.scadenza":
    "Poi la sostituzione finisce da sola: il sostituto non vede più le tue approvazioni in «Da fare» e non può più decidere. Le approvazioni non hanno mai lasciato te, quindi non c'è niente da riprendere. Le decisioni che ha già preso restano valide e nella storia.",
  "lavoro.minori.sostituti.scadenzaAltro":
    "Poi la sostituzione finisce da sola: il sostituto non vede più le approvazioni di {name} in «Da fare» e non può più decidere. Le approvazioni non hanno mai lasciato {name}. Le decisioni già prese restano valide e nella storia.",
  "lavoro.minori.sostituti.fineRiga": "Decide fino al {date}, compreso",
  "lavoro.minori.sostituti.fineRigaInCorso": "Finisce il {date} (compreso)",
} satisfies Source;
