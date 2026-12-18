// Percorso di una richiesta o di un impatto e «Cosa faccio adesso» (ondata «semplicità»).
// Le chiavi iniziano con «percorso.richiesta.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "percorso.richiesta.title": "Percorso",
  "percorso.richiesta.titleImpact": "Percorso dell'impatto",
  "percorso.richiesta.process": "Processo «{name}»",
  "percorso.richiesta.ofRequest": "Fa parte della richiesta {key}",
  "percorso.richiesta.loadError": "Il percorso non si è potuto caricare.",
  "percorso.richiesta.phases": "Fasi del processo",
  "percorso.richiesta.phase.done": "fatta",
  "percorso.richiesta.phase.current": "fase attuale",
  "percorso.richiesta.phase.next": "da fare",

  // Cosa faccio adesso
  "percorso.richiesta.now.title": "Cosa faccio adesso",
  "percorso.richiesta.now.mine": "Tocca a te",
  "percorso.richiesta.now.wait": "Nessuna azione per te adesso",
  "percorso.richiesta.now.nothing": "Nessuna azione per te: non c'è niente in attesa.",
  "percorso.richiesta.now.nudge": "Puoi sollecitare o ritirare l'approvazione",
  "percorso.richiesta.todo.decide": "Devi decidere l'approvazione «{detail}».",
  "percorso.richiesta.todo.compile_review": "Devi compilare il parere {detail} ({key}).",
  "percorso.richiesta.todo.exam_review": "Devi esaminare il parere {detail} ({key}) del team {who}.",
  "percorso.richiesta.todo.advance": "Puoi far avanzare la richiesta alla fase «{detail}».",
  "percorso.richiesta.todo.unblock":
    "Per passare a «{detail}» manca ancora qualcosa: lo trovi in cima, sotto i pulsanti dei passaggi.",
  "percorso.richiesta.todo.create_epic": "L'impatto è accettato ma il team non ha ancora un epic: puoi crearlo tu.",
  "percorso.richiesta.todo.wait_approval": "Aspetti l'approvazione «{detail}» di {who}.",
  "percorso.richiesta.todo.nudge_approval":
    "L'approvazione «{detail}» aspetta {who}: se tarda puoi sollecitarla, se non serve più puoi ritirarla.",
  "percorso.richiesta.todo.wait_review": {
    one: "Aspetti {count} parere: tocca a {who}.",
    other: "Aspetti {count} pareri: tocca a {who}.",
  },
  "percorso.richiesta.todo.wait_reviewAnon": { one: "Aspetti {count} parere.", other: "Aspetti {count} pareri." },
  "percorso.richiesta.todo.wait_team": {
    one: "Aspetti {count} impatto: tocca al team {who}.",
    other: "Aspetti {count} impatti: tocca ai team {who}.",
  },
  "percorso.richiesta.todo.wait_teamAnon": { one: "Aspetti {count} impatto.", other: "Aspetti {count} impatti." },
  "percorso.richiesta.todo.wait_work": {
    one: "Il lavoro dei team è in corso: manca {count} story.",
    other: "Il lavoro dei team è in corso: mancano {count} story.",
  },
  "percorso.richiesta.todo.wait_project":
    "La richiesta aspetta il progetto {key}, ora in «{detail}»: va avanti insieme a lui, da sola.",
  "percorso.richiesta.todo.nothing": "Nessuna azione per te: non c'è niente in attesa.",
  "percorso.richiesta.todo.project_cancelled":
    "Il progetto di questa richiesta è stato annullato: decidi tu che cosa farne, con i passaggi in cima alla pagina.",
  "percorso.richiesta.todo.project_cancelled_wait":
    "Il progetto di questa richiesta è stato annullato: chi governa la domanda decide che cosa farne.",
  "percorso.richiesta.act.decide": "Vai alla decisione",
  "percorso.richiesta.act.compile_review": "Apri il parere",
  "percorso.richiesta.act.exam_review": "Apri il parere",
  "percorso.richiesta.act.advance": "Vai ai passaggi",
  "percorso.richiesta.act.unblock": "Vedi cosa manca",
  "percorso.richiesta.act.create_epic": "Apri il piano",
  "percorso.richiesta.act.wait_approval": "Apri le approvazioni",
  "percorso.richiesta.act.nudge_approval": "Apri le approvazioni",
  "percorso.richiesta.act.wait_review": "Apri i pareri",
  "percorso.richiesta.act.wait_team": "Apri il piano",
  "percorso.richiesta.act.wait_work": "Apri il piano",
  "percorso.richiesta.act.wait_project": "Apri il progetto",

  // Chi è coinvolto
  "percorso.richiesta.involved.title": "Chi è coinvolto",
  "percorso.richiesta.involved.reviews": "Pareri",
  "percorso.richiesta.involved.reviewsCount": "{open} aperti, {closed} chiusi",
  "percorso.richiesta.involved.reviewsNone": "Nessun parere richiesto finora.",
  "percorso.richiesta.involved.mandatory": "obbligatorio",
  "percorso.richiesta.involved.open": "aperto",
  "percorso.richiesta.involved.closed": "chiuso",
  "percorso.richiesta.involved.approvals": "Approvazioni",
  "percorso.richiesta.involved.approvalsNone": "Nessuna approvazione in attesa.",
  "percorso.richiesta.involved.approval": "«{stage}»: {done} di {all}, aspetta {who}",
  "percorso.richiesta.involved.impacts": "Impatti per team",
  "percorso.richiesta.involved.impactsNone": "Nessun impatto: nessun team è stato coinvolto per lavoro.",
  "percorso.richiesta.involved.noTeam": "senza team",

  // Il lavoro
  "percorso.richiesta.work.title": "Il lavoro che ne nasce",
  "percorso.richiesta.work.request": "Richiesta",
  "percorso.richiesta.work.impacts": "Impatti",
  "percorso.richiesta.work.epics": "Epic dei team",
  "percorso.richiesta.work.stories": "Story chiuse",
  "percorso.richiesta.work.none":
    "Quando un team accetta un impatto nasce un epic nel suo spazio, e l'avanzamento delle story risale qui.",
  "percorso.richiesta.work.progress": "{done} story chiuse su {total} ({percent}%)",
  "percorso.richiesta.work.noStories": "nessuna story ancora",
  "percorso.richiesta.work.epic": "Epic {key} · team {team}",

  // Cosa succede dopo
  "percorso.richiesta.next.title": "Cosa succede dopo",
  "percorso.richiesta.next.closed": "La richiesta è conclusa: non ci sono altri passaggi.",
  "percorso.richiesta.next.none": "Da questa fase non ci sono passaggi che puoi vedere.",
  "percorso.richiesta.next.to": "Prossima fase: {name}",
  "percorso.richiesta.next.mine": "Lo puoi fare tu",
  "percorso.richiesta.next.notMine": "Lo fa chi ha il ruolo richiesto",
  "percorso.richiesta.next.ready": "Niente blocca il passaggio.",
  "percorso.richiesta.next.blockedBy": "Per passare serve:",
  "percorso.richiesta.next.waitReviews": {
    one: "chiudere {count} parere obbligatorio ({who})",
    other: "chiudere {count} pareri obbligatori ({who})",
  },
  "percorso.richiesta.next.waitReviewsAnon": {
    one: "chiudere {count} parere obbligatorio",
    other: "chiudere {count} pareri obbligatori",
  },
  "percorso.richiesta.next.waitApproval": "l'approvazione di {who}",
  "percorso.richiesta.next.others": "Altri passaggi possibili: {names}",
  "percorso.richiesta.next.rulesLabel": "Regole che scattano entrando in «{phase}»",
  "percorso.richiesta.next.noRules": "Entrando nella fase non scatta nessuna regola.",
  "percorso.richiesta.rule.open_review": "si apre il parere {name}",
  "percorso.richiesta.rule.assign_role": "si assegna il ruolo {role}",
  "percorso.richiesta.rule.create_epic": "si crea l'epic del team",
  "percorso.richiesta.rule.other": "scatta la regola «{rule}»",
  "percorso.richiesta.rule.when": "se {when}",
  "percorso.richiesta.rule.whenYes": "con i dati di oggi: sì",
  "percorso.richiesta.rule.whenNo": "con i dati di oggi: no",
  "percorso.richiesta.rule.perImpact": "per ogni impatto che soddisfa: {when}",
} satisfies Source;
