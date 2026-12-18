// Percorso guidato dell'amministratore. Chiavi con prefisso «path.».
import type { Source } from "../types";

export default {
  "path.mappa": "Vedi la mappa dei processi",
  "path.fai.team_without_members": "Aggiungi le persone al team",
  "path.fai.team_without_space": "Dai uno spazio di consegna al team",
  "path.fai.process_not_published": "Pubblica il processo",
  "path.fai.starter_process": "Adatta i processi",
  "path.fai.assessment_team_without_members": "Aggiungi le persone al team valutatore",
  "path.fai.assessment_without_rule": "Fai aprire la valutazione da un processo",
  "path.fai.missing_assessment_rule": "Correggi la regola nel processo",
  "path.fai.approval_without_policy": "Scegli chi approva",
  "path.fai.space_without_owner": "Dai un responsabile allo spazio",
  "path.fai.team_space_without_contact": "Scegli il referente del team",
  "path.fai.uncovered_roles": "Dai un ruolo a chi può farle",
  "path.inizia": "Inizia da qui",
  "path.issue.team_without_members": { one: "{count} team senza membri", other: "{count} team senza membri" },
  "path.issue.uncovered_roles": {
    one: "{count} azione che nessuno, a parte te, può fare",
    other: "{count} azioni che nessuno, a parte te, può fare",
  },
  "path.issue.team_without_space": {
    one: "{count} team senza spazio di consegna",
    other: "{count} team senza spazio di consegna",
  },
  "path.issue.process_not_published": {
    one: "{count} processo senza versione pubblicata",
    other: "{count} processi senza versione pubblicata",
  },
  "path.issue.starter_process": "Hai solo i processi di partenza: adattali alla tua organizzazione",
  "path.issue.assessment_team_without_members": {
    one: "{count} team valutatore senza membri",
    other: "{count} team valutatori senza membri",
  },
  "path.issue.assessment_without_rule": {
    one: "{count} tipo di valutazione che nessun processo apre",
    other: "{count} tipi di valutazione che nessun processo apre",
  },
  "path.issue.missing_assessment_rule": {
    one: "{count} regola apre una valutazione archiviata o inesistente",
    other: "{count} regole aprono una valutazione archiviata o inesistente",
  },
  "path.issue.approval_without_policy": {
    one: "{count} approvazione senza politica attiva",
    other: "{count} approvazioni senza politica attiva",
  },
  "path.issue.space_without_owner": {
    one: "{count} spazio di documentazione senza responsabile",
    other: "{count} spazi di documentazione senza responsabile",
  },
  "path.issue.team_space_without_contact": {
    one: "{count} spazio di un team senza referente: scegli il referente del team",
    other: "{count} spazi di team senza referente: scegli il referente di ogni team",
  },
} satisfies Source;
