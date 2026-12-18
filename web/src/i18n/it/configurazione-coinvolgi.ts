// Procedura guidata «Coinvolgi un team» (area «configurazione»): vedi docs/sviluppo/coinvolgi-team.md.
import type { Source } from "../types";

export default {
  "configurazione.coinvolgi.path": "configurazione / coinvolgi un team",
  "configurazione.coinvolgi.title": "Coinvolgi un team",
  "configurazione.coinvolgi.button": "Coinvolgi un team",
  "configurazione.coinvolgi.intro":
    "In pochi passi dici quale team vuoi coinvolgere, quando e cosa deve fare. Il resto lo scrive il sistema: tipo di valutazione, regola del processo e nuova versione.",
  "configurazione.coinvolgi.passi": "Passi della procedura",
  "configurazione.coinvolgi.passo": "{n}. {name}",
  "configurazione.coinvolgi.passo.team": "Quale team",
  "configurazione.coinvolgi.passo.quando": "Quando",
  "configurazione.coinvolgi.passo.cosa": "Cosa fa",
  "configurazione.coinvolgi.passo.conferma": "Conferma",
  "configurazione.coinvolgi.avanti": "Avanti",
  "configurazione.coinvolgi.indietro": "Indietro",

  "configurazione.coinvolgi.team.titolo": "Quale team vuoi coinvolgere?",
  "configurazione.coinvolgi.team.esistente": "Un team che c'è già",
  "configurazione.coinvolgi.team.scegli": "Scegli il team",
  "configurazione.coinvolgi.team.nuovo": "Un team nuovo: lo creo ora",
  "configurazione.coinvolgi.team.nome": "Nome del team",
  "configurazione.coinvolgi.team.soloEsistenti":
    "Puoi scegliere un team che c'è già. Per crearne uno nuovo serve il permesso di modificare l'architettura: chiedilo a chi amministra l'organizzazione.",

  "configurazione.coinvolgi.quando.titolo": "Quando entra in gioco?",
  "configurazione.coinvolgi.quando.processo": "Per quale processo",
  "configurazione.coinvolgi.quando.fase": "In quale momento",
  "configurazione.coinvolgi.quando.allaCreazione": "Appena la richiesta viene creata",
  "configurazione.coinvolgi.quando.entrando": "Quando la richiesta entra in «{phase}»",
  "configurazione.coinvolgi.quando.condizione": "Solo se",
  "configurazione.coinvolgi.quando.condizioneAiuto":
    "Facoltativo: senza condizione il team viene coinvolto per ogni richiesta.",
  "configurazione.coinvolgi.quando.richieste": "richieste",
  "configurazione.coinvolgi.quando.nessunProcesso":
    "Non c'è ancora un processo per le richieste: creane uno da «Processi».",

  "configurazione.coinvolgi.cosa.titolo": "Cosa deve fare il team?",
  "configurazione.coinvolgi.cosa.parere": "Dare un parere",
  "configurazione.coinvolgi.cosa.parereAiuto":
    "Il team compila un questionario e decide l'esito. Il questionario di partenza è minimo: lo modifichi dopo.",
  "configurazione.coinvolgi.cosa.obbligatorio": "Il parere è obbligatorio",
  "configurazione.coinvolgi.cosa.lavoro": "Fare del lavoro",
  "configurazione.coinvolgi.cosa.lavoroAiuto":
    "La richiesta apre un impatto per il team. Quando il team lo accetta nasce un epic nel suo spazio, e l'avanzamento torna alla richiesta.",

  "configurazione.coinvolgi.conferma.titolo": "Ecco cosa verrà scritto",
  "configurazione.coinvolgi.conferma.scrivi": "Conferma e scrivi",
  "configurazione.coinvolgi.sintesi.intro": "Se confermi, il sistema scrive queste cose:",
  "configurazione.coinvolgi.sintesi.introFatto": "Il sistema ha scritto queste cose:",
  "configurazione.coinvolgi.sintesi.teamNuovo": "nuovo team «{team}», con il suo spazio di lavoro",
  "configurazione.coinvolgi.sintesi.teamValutatore":
    "nuovo team valutatore «{team}» (le persone si aggiungono dal gruppo con lo stesso nome)",
  "configurazione.coinvolgi.sintesi.tipoObbligatorio": "nuovo tipo di valutazione «{name}», obbligatorio",
  "configurazione.coinvolgi.sintesi.tipoFacoltativo": "nuovo tipo di valutazione «{name}», facoltativo",
  "configurazione.coinvolgi.sintesi.questionario":
    "un questionario di partenza con due domande, che puoi cambiare dopo",
  "configurazione.coinvolgi.sintesi.regola": "nuova regola nel processo «{process}»: {event} {does}",
  "configurazione.coinvolgi.sintesi.regolaCondizione":
    "nuova regola nel processo «{process}»: {event}, se {condition}, {does}",
  "configurazione.coinvolgi.sintesi.entrando": "entrando in «{phase}»",
  "configurazione.coinvolgi.sintesi.allaCreazione": "appena la richiesta viene creata",
  "configurazione.coinvolgi.sintesi.apreParere": "apre il parere",
  "configurazione.coinvolgi.sintesi.creaImpatto": "crea l'impatto per il team «{team}»",
  "configurazione.coinvolgi.sintesi.e": " e ",
  "configurazione.coinvolgi.sintesi.versione": "nuova versione {n} del processo «{process}»",
  "configurazione.coinvolgi.sintesi.gruppoVuoto":
    "Il gruppo «{team}» è nuovo e senza persone: aggiungile da Persone, altrimenti nessuno potrà dare il parere.",
  "configurazione.coinvolgi.sintesi.avviate":
    "Le richieste già avviate restano sulla loro versione del processo: la regola vale per quelle nuove.",

  "configurazione.coinvolgi.fatto.titolo": "Il team «{team}» è coinvolto",
  "configurazione.coinvolgi.fatto.vediRegola": "Vedi la regola",
  "configurazione.coinvolgi.fatto.modificaQuestionario": "Modifica il questionario",
  "configurazione.coinvolgi.fatto.altro": "Coinvolgi un altro team",
} satisfies Source;
