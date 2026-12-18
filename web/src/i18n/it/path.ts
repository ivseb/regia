// Percorso guidato dell'amministratore. Chiavi con prefisso «path.».
import type { Source } from "../types";

export default {
  "path.mappa": "Vedi la mappa dei processi",
  "path.fai.team_senza_membri": "Aggiungi le persone al team",
  "path.fai.team_senza_spazio": "Dai uno spazio di consegna al team",
  "path.fai.processo_non_pubblicato": "Pubblica il processo",
  "path.fai.processo_di_partenza": "Adatta i processi",
  "path.fai.valutazione_team_senza_membri": "Aggiungi le persone al team valutatore",
  "path.fai.valutazione_senza_regola": "Fai aprire la valutazione da un processo",
  "path.fai.regola_valutazione_mancante": "Correggi la regola nel processo",
  "path.fai.approvazione_senza_politica": "Scegli chi approva",
  "path.fai.spazio_senza_responsabile": "Dai un responsabile allo spazio",
  "path.fai.spazio_team_senza_referente": "Scegli il referente del team",
  "path.fai.ruoli_scoperti": "Dai un ruolo a chi può farle",
  "path.inizia": "Inizia da qui",
  "path.issue.team_senza_membri": { one: "{count} team senza membri", other: "{count} team senza membri" },
  "path.issue.ruoli_scoperti": {
    one: "{count} azione che nessuno, a parte te, può fare",
    other: "{count} azioni che nessuno, a parte te, può fare",
  },
  "path.issue.team_senza_spazio": {
    one: "{count} team senza spazio di consegna",
    other: "{count} team senza spazio di consegna",
  },
  "path.issue.processo_non_pubblicato": {
    one: "{count} processo senza versione pubblicata",
    other: "{count} processi senza versione pubblicata",
  },
  "path.issue.processo_di_partenza": "Hai solo i processi di partenza: adattali alla tua organizzazione",
  "path.issue.valutazione_team_senza_membri": {
    one: "{count} team valutatore senza membri",
    other: "{count} team valutatori senza membri",
  },
  "path.issue.valutazione_senza_regola": {
    one: "{count} tipo di valutazione che nessun processo apre",
    other: "{count} tipi di valutazione che nessun processo apre",
  },
  "path.issue.regola_valutazione_mancante": {
    one: "{count} regola apre una valutazione archiviata o inesistente",
    other: "{count} regole aprono una valutazione archiviata o inesistente",
  },
  "path.issue.approvazione_senza_politica": {
    one: "{count} approvazione senza politica attiva",
    other: "{count} approvazioni senza politica attiva",
  },
  "path.issue.spazio_senza_responsabile": {
    one: "{count} spazio di documentazione senza responsabile",
    other: "{count} spazi di documentazione senza responsabile",
  },
  "path.issue.spazio_team_senza_referente": {
    one: "{count} spazio di un team senza referente: scegli il referente del team",
    other: "{count} spazi di team senza referente: scegli il referente di ogni team",
  },
} satisfies Source;
