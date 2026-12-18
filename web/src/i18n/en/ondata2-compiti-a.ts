import type { Translation } from "../types";
import type it from "../it/ondata2-compiti-a";

export default {
  "ondata2.a.rimedio.riskAssessment": "Open “Assess and treat”",

  "ondata2.a.campi.altrove.risk":
    "The risk has no extra fields: the assessment on the matrix, treatment, plan and owner are in the “{tab}” tab, under “Assess and treat”.",
  "ondata2.a.campi.altrove.incident":
    "The incident has no extra fields: impacts, classification, notifications and timeline are in the “{tab}” tab.",
  "ondata2.a.campi.altrove.ict_provider":
    "The provider has no extra fields: details, contracts and the applications it serves are in the “{tab}” tab.",
  "ondata2.a.campi.altrove.control":
    "The control has no extra fields: covered requirements, effectiveness and evidence are in the “{tab}” tab.",
  "ondata2.a.campi.altrove.evidence":
    "The evidence has no extra fields: controls, validity and validation are in the “{tab}” tab.",
  "ondata2.a.campi.altrove.bia": "The BIA has no extra fields: the impact grid, RTO and RPO are in the “{tab}” tab.",
  "ondata2.a.campi.altrove.resilience_test":
    "The test has no extra fields: scenario, outcome and findings are in the “{tab}” tab.",
  "ondata2.a.campi.altrove.apri": "Open “{tab}”",

  "ondata2.a.rischio.prossimo": "Next step",
  "ondata2.a.rischio.prossimo.inerente":
    "Assess the inherent likelihood and impact on the matrix: without them the risk cannot move to “Assessed”.",
  "ondata2.a.rischio.prossimo.trattamento":
    "Choose the treatment: mitigate, transfer or avoid with a plan and a due date (then “Start the treatment”), or accept with the residual risk assessed (then “Request acceptance”).",
  "ondata2.a.rischio.prossimo.piano": "To start the treatment you need the plan and its due date.",
  "ondata2.a.rischio.prossimo.residuo":
    "Assess the residual risk: it is needed to request acceptance and to complete the treatment.",

  "ondata2.a.segnala.fatto": "You reported risk {key}.",
  "ondata2.a.segnala.chi":
    "{who} takes it over: assesses it on the matrix, chooses the owner and the treatment. You get the updates on the risk page.",
  "ondata2.a.segnala.chiRiskManager":
    "The risk manager takes it over: assesses it on the matrix, chooses the owner and the treatment. You get the updates on the risk page.",
  "ondata2.a.segnala.apri": "Open {key}",
  "ondata2.a.segnala.altro": "Report another risk",
  "ondata2.a.segnala.chiudi": "Close",

  "ondata2.a.seduta.nonSposta": "This decision stays in the meeting records and does not move the request.",
  "ondata2.a.seduta.serve": "To move it forward the “{stage}” approval is needed, decided by {who}.",
  "ondata2.a.seduta.serveSenzaNomi":
    "To move it forward the “{stage}” approval is needed, which has no approvers yet: ask whoever configures approvals.",
  "ondata2.a.seduta.nessunaAperta":
    "There is no open approval on the request: whoever follows it moves it forward from its page.",
  "ondata2.a.seduta.apriRichiesta": "Open {key}",
  "ondata2.a.seduta.dopo": "The decision is on record: the request stays in “{state}”.",
  "ondata2.a.seduta.presente": "You will be marked present; mark the others in the attendance.",
  "ondata2.a.seduta.fuoriData":
    "The meeting is scheduled for {date}, not today. If you start it now it is recorded as held today.",
  "ondata2.a.seduta.iniziaComunque": "Start anyway",

  "ondata2.a.crisi.gdpr": "GDPR · Notification to the data protection authority",
  "ondata2.a.crisi.gdprScaduta":
    "The 72-hour limit has passed: send the notification now, with the reasons for the delay.",
  "ondata2.a.crisi.gdprChi": "The DPO sends it: {dpos}.",
  "ondata2.a.crisi.gdprApri": "Open the DPO view",

  "ondata2.a.violazione.segnala": "Report a breach",
  "ondata2.a.violazione.aiuto":
    "An incident opens already marked as a personal data breach: the 72-hour limit starts from detection.",
  "ondata2.a.violazione.nota": "Personal data involved",
  "ondata2.a.violazione.notaEsempio": "E.g. email addresses and phone numbers of about 2,000 customers",
  "ondata2.a.violazione.registra": "Record the breach",
  "ondata2.a.violazione.fatto": "Breach recorded on incident {key}.",
  "ondata2.a.violazione.chiApre":
    "A breach is recorded on an incident, and incidents are opened by the incident manager: {who}. Tell them what happened and when you found out: as soon as they open it the breach shows up here.",
  "ondata2.a.violazione.chiApreNessuno":
    "A breach is recorded on an incident, but nobody has the incident manager role: ask the administrator to assign it.",

  "ondata2.a.req.nessuno": "No linked controls.",
  "ondata2.a.req.nessunoChi": "No linked controls: whoever manages compliance links them.",
  "ondata2.a.req.gruppo": "This item groups other items: controls are linked to the items below.",
  "ondata2.a.req.collega": "Link an existing control",
  "ondata2.a.req.scegli": "Choose a control",
  "ondata2.a.req.collegaOk": "Link",
  "ondata2.a.req.nuovo": "New control for this requirement",
  "ondata2.a.req.nuovoTitolo": "Control title",
  "ondata2.a.req.nuovoEsempio": "E.g. Annual review of the ICT risk management framework",
  "ondata2.a.req.crea": "Create the control",
  "ondata2.a.req.annulla": "Cancel",

  "ondata2.a.crumb.auditSpace": "auditor's space",
} satisfies Translation<typeof it>;
