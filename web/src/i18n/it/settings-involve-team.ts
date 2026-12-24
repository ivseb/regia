// Procedura guidata «Coinvolgi un team» (area «configurazione»): vedi docs/development/involve-team.md.
import type { Source } from "../types";

export default {
  "settings.coinvolgi.path": "configurazione / coinvolgi un team",
  "settings.coinvolgi.title": "Coinvolgi un team",
  "settings.coinvolgi.button": "Coinvolgi un team",
  "settings.coinvolgi.intro":
    "In pochi passi dici quale team vuoi coinvolgere, quando e cosa deve fare. Il resto lo scrive il sistema: tipo di valutazione, regola del processo e nuova versione.",
  "settings.coinvolgi.whoCan":
    "Coinvolgere un team cambia un processo: lo fa chi amministra i processi o l'organizzazione. Chiedi a loro e di' quale team serve e quando.",
  "settings.coinvolgi.passi": "Passi della procedura",
  "settings.coinvolgi.passo": "{n}. {name}",
  "settings.coinvolgi.passo.team": "Quale team",
  "settings.coinvolgi.passo.quando": "Quando",
  "settings.coinvolgi.passo.cosa": "Cosa fa",
  "settings.coinvolgi.passo.conferma": "Conferma",
  "settings.coinvolgi.avanti": "Avanti",
  "settings.coinvolgi.indietro": "Indietro",

  "settings.coinvolgi.team.titolo": "Quale team vuoi coinvolgere?",
  "settings.coinvolgi.team.existing": "Un team che c'è già",
  "settings.coinvolgi.team.choose": "Scegli il team",
  "settings.coinvolgi.team.nuovo": "Un team nuovo: lo creo ora",
  "settings.coinvolgi.team.nome": "Nome del team",
  "settings.coinvolgi.team.onlyExisting":
    "Puoi scegliere un team che c'è già. Per crearne uno nuovo serve il permesso di modificare l'architettura: chiedilo a chi amministra l'organizzazione.",

  "settings.coinvolgi.quando.titolo": "Quando entra in gioco?",
  "settings.coinvolgi.quando.processo": "Per quale processo",
  "settings.coinvolgi.quando.chooseProcess": "Scegli il processo",
  "settings.coinvolgi.quando.fase": "In quale momento",
  "settings.coinvolgi.quando.onCreation": "Appena la richiesta viene creata",
  "settings.coinvolgi.quando.entrando": "Quando la richiesta entra in «{phase}»",
  "settings.coinvolgi.quando.condizione": "Solo se",
  "settings.coinvolgi.quando.conditionHelp":
    "Facoltativo: senza condizione il team viene coinvolto per ogni richiesta.",
  "settings.coinvolgi.quando.richieste": "richieste",
  "settings.coinvolgi.quando.noProcess": "Non c'è ancora un processo per le richieste: creane uno da «Processi».",

  "settings.coinvolgi.cosa.titolo": "Cosa deve fare il team?",
  "settings.coinvolgi.cosa.parere": "Dare un parere",
  "settings.coinvolgi.cosa.opinionHelp":
    "Il team compila un questionario e decide l'esito. Il questionario di partenza è minimo: lo modifichi dopo.",
  "settings.coinvolgi.cosa.obbligatorio": "Il parere è obbligatorio",
  "settings.coinvolgi.cosa.lavoro": "Fare del lavoro",
  "settings.coinvolgi.cosa.workHelp":
    "La richiesta apre un impatto per il team. Quando il team lo accetta nasce un epic nel suo spazio, e l'avanzamento torna alla richiesta.",

  "settings.coinvolgi.conferma.titolo": "Ecco cosa verrà scritto",
  "settings.coinvolgi.conferma.scrivi": "Conferma e scrivi",
  "settings.coinvolgi.sintesi.intro": "Se confermi, il sistema scrive queste cose:",
  "settings.coinvolgi.sintesi.introFact": "Il sistema ha scritto queste cose:",
  "settings.coinvolgi.sintesi.newTeam": "nuovo team «{team}», con il suo spazio di lavoro",
  "settings.coinvolgi.sintesi.typeRequired": "nuovo tipo di valutazione «{name}», obbligatorio",
  "settings.coinvolgi.sintesi.typeOptional": "nuovo tipo di valutazione «{name}», facoltativo",
  "settings.coinvolgi.sintesi.questionario": "un questionario di partenza con due domande, che puoi cambiare dopo",
  "settings.coinvolgi.sintesi.regola": "nuova regola nel processo «{process}»: {event} {does}",
  "settings.coinvolgi.sintesi.ruleCondition": "nuova regola nel processo «{process}»: {event}, se {condition}, {does}",
  "settings.coinvolgi.sintesi.entrando": "entrando in «{phase}»",
  "settings.coinvolgi.sintesi.onCreation": "appena la richiesta viene creata",
  "settings.coinvolgi.sintesi.opensOpinion": "apre il parere",
  "settings.coinvolgi.sintesi.createImpact": "crea l'impatto per il team «{team}»",
  "settings.coinvolgi.sintesi.e": " e ",
  "settings.coinvolgi.sintesi.versione": "nuova versione {n} del processo «{process}»",
  "settings.coinvolgi.sintesi.emptyTeam":
    "Il team «{team}» è senza persone: aggiungile in Organizzazione, altrimenti nessuno potrà dare il parere.",
  "settings.coinvolgi.sintesi.started_f_pl":
    "Le richieste già avviate restano sulla loro versione del processo: la regola vale per quelle nuove.",

  "settings.coinvolgi.fatto.titolo": "Il team «{team}» è coinvolto",
  "settings.coinvolgi.fatto.seeRule": "Vedi la regola",
  "settings.coinvolgi.fatto.editQuestionnaire": "Modifica il questionario",
  "settings.coinvolgi.fatto.altro": "Coinvolgi un altro team",
} satisfies Source;
