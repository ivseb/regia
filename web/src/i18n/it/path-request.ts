// Percorso di una richiesta o di un impatto e «Cosa faccio adesso».
// Le chiavi iniziano con «percorso.richiesta.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "path.richiesta.title": "Percorso",
  "path.richiesta.titleImpact": "Percorso dell'impatto",
  "path.richiesta.process": "Processo «{name}»",
  "path.richiesta.ofRequest": "Fa parte della richiesta {key}",
  "path.richiesta.loadError": "Il percorso non si è potuto caricare.",
  "path.richiesta.phases": "Fasi del processo",
  "path.richiesta.phase.done": "fatta",
  "path.richiesta.phase.current": "fase attuale",
  "path.richiesta.phase.next": "da fare",

  // Cosa faccio adesso
  "path.richiesta.now.title": "Cosa faccio adesso",
  "path.richiesta.now.mine": "Tocca a te",
  "path.richiesta.now.wait": "Nessuna azione per te adesso",
  "path.richiesta.now.nothing": "Nessuna azione per te: non c'è niente in attesa.",
  "path.richiesta.now.nudge": "Puoi sollecitare o ritirare l'approvazione",
  "path.richiesta.todo.decide": "Devi decidere l'approvazione «{detail}».",
  "path.richiesta.todo.compile_review": "Devi compilare il parere {detail} ({key}).",
  "path.richiesta.todo.exam_review": "Devi esaminare il parere {detail} ({key}) del team {who}.",
  "path.richiesta.todo.advance": "Puoi far avanzare la richiesta alla fase «{detail}».",
  "path.richiesta.todo.unblock":
    "Per passare a «{detail}» manca ancora qualcosa: lo trovi in cima, sotto i pulsanti dei passaggi.",
  "path.richiesta.todo.unblockMissing": "Per passare a «{detail}» manca: {what}.",
  "path.richiesta.todo.answer_questions": {
    one: "Aspettano la tua risposta: «{detail}»",
    other: "{count} domande aspettano la tua risposta.",
  },
  "path.richiesta.todo.verify_estimate": "Leggi la stima e di' se ti torna: su quella si scrive il budget.",
  "path.richiesta.todo.decide_estimate":
    "{who} propone un'altra stima: decidi se usarla. Su quella si scrive il budget.",
  "path.richiesta.todo.wait_estimate_decision": "C'è una stima diversa da quella della richiesta: decide {who}.",
  "path.richiesta.todo.wait_estimate":
    "Prima conviene avere la stima verificata da {who}: su quella si scrive il budget.",
  "path.richiesta.todo.name_estimator":
    "Prima conviene far verificare la stima: indica chi conosce il lavoro. Su quella si scrive il budget.",
  "path.richiesta.todo.create_epic": "L'impatto è accettato ma il team non ha ancora un epic: puoi crearlo tu.",
  "path.richiesta.todo.wait_approval": "Aspetti l'approvazione «{detail}» di {who}.",
  "path.richiesta.todo.nudge_approval":
    "L'approvazione «{detail}» aspetta {who}: se tarda puoi sollecitarla, se non serve più puoi ritirarla.",
  "path.richiesta.todo.wait_review": {
    one: "Aspetti {count} parere: tocca a {who}.",
    other: "Aspetti {count} pareri: tocca a {who}.",
  },
  "path.richiesta.todo.wait_reviewAnon": { one: "Aspetti {count} parere.", other: "Aspetti {count} pareri." },
  "path.richiesta.todo.wait_team": {
    one: "Aspetti {count} impatto: tocca al team {who}.",
    other: "Aspetti {count} impatti: tocca ai team {who}.",
  },
  "path.richiesta.todo.wait_teamAnon": { one: "Aspetti {count} impatto.", other: "Aspetti {count} impatti." },
  "path.richiesta.todo.wait_work": {
    one: "Il lavoro dei team è in corso: manca {count} story.",
    other: "Il lavoro dei team è in corso: mancano {count} story.",
  },
  "path.richiesta.todo.wait_project":
    "La richiesta aspetta il progetto {key}, ora in «{detail}»: va avanti insieme a lui, da sola.",
  "path.richiesta.todo.nothing": "Nessuna azione per te: non c'è niente in attesa.",
  "path.richiesta.todo.project_cancelled":
    "Il progetto di questa richiesta è stato annullato: decidi tu che cosa farne, con i passaggi in cima alla pagina.",
  "path.richiesta.todo.project_cancelled_wait":
    "Il progetto di questa richiesta è stato annullato: chi governa la domanda decide che cosa farne.",
  "path.richiesta.act.decide": "Vai alla decisione",
  "path.richiesta.act.compile_review": "Apri il parere",
  "path.richiesta.act.exam_review": "Apri il parere",
  "path.richiesta.act.advance": "Vai ai passaggi",
  "path.richiesta.act.unblock": "Vedi cosa manca",
  "path.richiesta.act.decide_estimate": "Vai alla stima",
  "path.richiesta.act.answer_questions": "Vai a rispondere",
  "path.richiesta.act.verify_estimate": "Vai alla stima",
  "path.richiesta.act.name_estimator": "Indica chi",
  "path.richiesta.act.create_epic": "Apri il piano",
  "path.richiesta.act.wait_approval": "Apri le approvazioni",
  "path.richiesta.act.nudge_approval": "Apri le approvazioni",
  "path.richiesta.act.wait_review": "Apri i pareri",
  "path.richiesta.act.wait_team": "Apri il piano",
  "path.richiesta.act.wait_work": "Apri il piano",
  "path.richiesta.act.wait_project": "Apri il progetto",

  // Chi è coinvolto
  "path.richiesta.involved.title": "Chi è coinvolto",
  "path.richiesta.involved.reviews": "Pareri",
  "path.richiesta.involved.reviewsCount": "{open} aperti, {closed} chiusi",
  "path.richiesta.involved.mandatory": "obbligatorio",
  "path.richiesta.involved.open": "aperto",
  "path.richiesta.involved.closed": "chiuso",
  "path.richiesta.involved.approvals": "Approvazioni",
  "path.richiesta.involved.approval": "«{stage}»: {done} di {all}, aspetta {who}",
  "path.richiesta.involved.impacts": "Impatti per team",
  "path.richiesta.involved.noTeam": "senza team",

  // Il lavoro
  "path.richiesta.work.title": "Il lavoro che ne nasce",
  "path.richiesta.work.request": "Richiesta",
  "path.richiesta.work.impacts": "Impatti",
  "path.richiesta.work.epics": "Epic dei team",
  "path.richiesta.work.stories": "Story chiuse",
  "path.richiesta.work.progress": "{done} story chiuse su {total} ({percent}%)",
  "path.richiesta.work.noStories": "nessuna story ancora",
  "path.richiesta.work.epic": "Epic {key} · team {team}",

  // Cosa succede dopo
  "path.richiesta.next.title": "Cosa succede dopo",
  "path.richiesta.next.none": "Da questa fase non ci sono passaggi che puoi vedere.",
  "path.richiesta.next.to": "Prossima fase: {name}",
  "path.richiesta.next.mine": "Lo puoi fare tu",
  "path.richiesta.next.notMine": "Lo fa chi ha il ruolo richiesto",
  "path.richiesta.next.ready": "Niente blocca il passaggio.",
  "path.richiesta.next.blockedBy": "Per passare serve:",
  "path.richiesta.next.waitReviews": {
    one: "chiudere {count} parere obbligatorio ({who})",
    other: "chiudere {count} pareri obbligatori ({who})",
  },
  "path.richiesta.next.waitReviewsAnon": {
    one: "chiudere {count} parere obbligatorio",
    other: "chiudere {count} pareri obbligatori",
  },
  "path.richiesta.next.waitApproval": "l'approvazione di {who}",
  "path.richiesta.next.others": "Altri passaggi possibili: {names}",
  "path.richiesta.next.rulesLabel": "Regole che scattano entrando in «{phase}»",
  "path.richiesta.next.noRules": "Entrando nella fase non scatta nessuna regola.",
  "path.richiesta.rule.open_review": "si apre il parere {name}",
  "path.richiesta.rule.assign_role": "si assegna il ruolo {role}",
  "path.richiesta.rule.create_epic": "si crea l'epic del team",
  "path.richiesta.rule.other": "scatta la regola «{rule}»",
  "path.richiesta.rule.when": "se {when}",
  "path.richiesta.rule.whenYes": "con i dati di oggi: sì",
  "path.richiesta.rule.whenNo": "con i dati di oggi: no",
  "path.richiesta.rule.perImpact": "per ogni impatto che soddisfa: {when}",
} satisfies Source;
