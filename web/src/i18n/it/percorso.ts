// Percorso guidato dell'amministratore (ondata «semplicità»). Chiavi con prefisso «percorso.».
import type { Source } from "../types";

export default {
  "percorso.mappa": "Vedi la mappa dei processi",
  "percorso.fai.team_senza_membri": "Aggiungi le persone al team",
  "percorso.fai.team_senza_spazio": "Dai uno spazio di consegna al team",
  "percorso.fai.processo_non_pubblicato": "Pubblica il processo",
  "percorso.fai.processo_di_partenza": "Adatta i processi",
  "percorso.fai.valutazione_team_senza_membri": "Aggiungi le persone al team valutatore",
  "percorso.fai.valutazione_senza_regola": "Fai aprire la valutazione da un processo",
  "percorso.fai.regola_valutazione_mancante": "Correggi la regola nel processo",
  "percorso.fai.approvazione_senza_politica": "Scegli chi approva",
  "percorso.fai.spazio_senza_responsabile": "Dai un responsabile allo spazio",
  "percorso.fai.spazio_team_senza_referente": "Scegli il referente del team",
  "percorso.fai.ruoli_scoperti": "Dai un ruolo a chi può farle",
  "percorso.inizia": "Inizia da qui",
  "percorso.issue.team_senza_membri": { one: "{count} team senza membri", other: "{count} team senza membri" },
  "percorso.issue.ruoli_scoperti": {
    one: "{count} azione che nessuno, a parte te, può fare",
    other: "{count} azioni che nessuno, a parte te, può fare",
  },
  "percorso.issue.team_senza_spazio": {
    one: "{count} team senza spazio di consegna",
    other: "{count} team senza spazio di consegna",
  },
  "percorso.issue.processo_non_pubblicato": {
    one: "{count} processo senza versione pubblicata",
    other: "{count} processi senza versione pubblicata",
  },
  "percorso.issue.processo_di_partenza": "Hai solo i processi di partenza: adattali alla tua organizzazione",
  "percorso.issue.valutazione_team_senza_membri": {
    one: "{count} team valutatore senza membri",
    other: "{count} team valutatori senza membri",
  },
  "percorso.issue.valutazione_senza_regola": {
    one: "{count} tipo di valutazione che nessun processo apre",
    other: "{count} tipi di valutazione che nessun processo apre",
  },
  "percorso.issue.regola_valutazione_mancante": {
    one: "{count} regola apre una valutazione archiviata o inesistente",
    other: "{count} regole aprono una valutazione archiviata o inesistente",
  },
  "percorso.issue.approvazione_senza_politica": {
    one: "{count} approvazione senza politica attiva",
    other: "{count} approvazioni senza politica attiva",
  },
  "percorso.issue.spazio_senza_responsabile": {
    one: "{count} spazio di documentazione senza responsabile",
    other: "{count} spazi di documentazione senza responsabile",
  },
  "percorso.issue.spazio_team_senza_referente": {
    one: "{count} spazio di un team senza referente: scegli il referente del team",
    other: "{count} spazi di team senza referente: scegli il referente di ogni team",
  },
} satisfies Source;
