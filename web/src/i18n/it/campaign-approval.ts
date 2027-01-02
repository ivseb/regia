import type { Source } from "../types";

// Una sola approvazione per tutta la campagna.
export default {
  "campaign.approval.how": "Come si approva chi è dentro",
  "campaign.approval.each": "Ogni richiesta per conto suo",
  "campaign.approval.eachHelp": "Ognuna chiede le sue firme: il budget e il passaggio di fase.",
  "campaign.approval.together": "Una sola approvazione per tutte",
  "campaign.approval.togetherHelp": "Si firma l'elenco una volta: vale per i budget e per il passaggio di fase.",
  "campaign.approval.ask": "Approva tutte insieme…",
  "campaign.approval.title": "Una sola approvazione per tutte",
  "campaign.approval.text":
    "Chi decide legge l'elenco delle richieste dentro, con i loro soldi, e firma una volta. Con un sì i budget sono approvati per l'importo deciso e le richieste vanno avanti senza altre firme.",
  "campaign.approval.who": "Chi firma",
  "campaign.approval.decider.body": "Un organo",
  "campaign.approval.decider.group": "Un gruppo",
  "campaign.approval.decider.member": "Una persona",
  "campaign.approval.decider.self": "Decido io, adesso",
  "campaign.approval.selfHelp": "Le richieste partono subito: la decisione resta a tuo nome.",
  "campaign.approval.nobody":
    "Serve un organo che decide: si crea in «Organi e sedute». Oppure chiedi a chi segue la finanza di farlo al posto tuo.",
  "campaign.approval.moveTo": "Dopo il sì le richieste passano a",
  "campaign.approval.moveHelp": "Se quella fase chiede un'approvazione, vale già questa.",
  "campaign.approval.send": "Manda in approvazione",
  "campaign.approval.decideNow": "Approva e avvia le richieste",
  "campaign.approval.waits": "Aspetta l'approvazione di {who}.",
  "campaign.approval.askedBy": "L'ha chiesta {name}.",
  "campaign.approval.waitsHelp":
    "Fino ad allora i budget delle richieste dentro non si mandano per conto loro. Per riaprire la campagna ritira prima la richiesta.",
  "campaign.approval.decide": "Leggi e decidi",
  "campaign.approval.rejected": "Non approvata da {who}.",
  "campaign.approval.deferred": "Rimandata da {who}.",
  "campaign.approval.approvedBy": "Approvata da {who} il {when}.",
  "campaign.approval.approved": "Approvata il {when}.",
  "campaign.approval.effect": "I budget delle richieste dentro sono approvati.",
  "campaign.approval.effectMove":
    "I budget delle richieste dentro sono approvati e il passaggio a «{phase}» è già deciso.",
  "campaign.approval.left": {
    one: "{count} richiesta aspetta ancora qualcosa",
    other: "{count} richieste aspettano ancora qualcosa",
  },
  "campaign.approval.sum": {
    one: "{count} richiesta, {amount} nel {year}",
    other: "{count} richieste, {amount} nel {year}",
  },
  "campaign.approval.sumLater": {
    one: "{count} richiesta, {amount} nel {year} e {later} negli anni dopo",
    other: "{count} richieste, {amount} nel {year} e {later} negli anni dopo",
  },
  "campaign.approval.ofFund": "su {budget} di «{fund}».",
  "campaign.approval.ofYear": "su {budget} di budget dell'anno.",
  "campaign.approval.out": {
    one: "Ne resta fuori {count}, che chiedeva {amount}.",
    other: "Ne restano fuori {count}, che chiedevano {amount}.",
  },
  "campaign.approval.colRequest": "Richiesta",
  "campaign.approval.colLater": "Anni dopo",
  "campaign.approval.restricted": "Richiesta riservata",
  "campaign.approval.yes": "Con un sì questi budget sono approvati, senza altre firme.",
  "campaign.approval.yesMove":
    "Con un sì questi budget sono approvati e le richieste passano a «{phase}», senza altre firme.",
  "campaign.approval.notif.approved": {
    one: "«{campaign}» è approvata: {count} richiesta è partita",
    other: "«{campaign}» è approvata: {count} richieste sono partite",
  },
  "campaign.approval.notif.left": {
    one: "{count} aspetta ancora qualcosa",
    other: "{count} aspettano ancora qualcosa",
  },
  "campaign.approval.notif.refused": "«{campaign}» non è stata approvata: {reason}",
} satisfies Source;
