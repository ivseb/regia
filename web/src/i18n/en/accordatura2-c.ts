// Tuning 2, C: one getting-started guide, role-based menu, breaches only once assessed by the DPO, teams in one place.
import type { Translation } from "../types";
import type it from "../it/accordatura2-c";

export default {
  "accordatura2.c.avvio.ingresso":
    "The steps to set up the organization, with what is missing and what does not add up. For new and already active organizations.",
  "accordatura2.c.avvio.step.spazi.title": "Workspaces",
  "accordatura2.c.avvio.step.spazi.text":
    "The containers for requests, work and documents. Each workspace has an owner.",
  "accordatura2.c.avvio.step.spazi.done": {
    one: "{count} workspace, with its owner.",
    other: "{count} workspaces, each with its owner.",
  },
  "accordatura2.c.avvio.step.spazi.todo": "There is no workspace yet, or one still has no owner.",
  "accordatura2.c.avvio.step.valutazioni.title": "Reviews and approvals",
  "accordatura2.c.avvio.step.valutazioni.text":
    "Who reviews and who approves, and when it applies. Reviews open from process rules; approvals from phase changes.",
  "accordatura2.c.avvio.step.valutazioni.done": "Reviews and approvals have been defined, or brought in by a template.",
  "accordatura2.c.avvio.step.valutazioni.todo": "No reviews or approval rules yet: define them or apply a template.",
  "accordatura2.c.menu.mostraTutto": "Show the whole menu",
  "accordatura2.c.menu.soloMio": "Show only my menu",
  "accordatura2.c.privacy.daValutare": "To assess ({n})",
  "accordatura2.c.privacy.daValutareAiuto":
    "Incidents that touch an application with personal data or a processing activity and that nobody has assessed yet. There is no countdown until you decide it is a breach.",
  "accordatura2.c.privacy.daValutareLista": "Incidents to assess",
  "accordatura2.c.privacy.altri": "Other incidents",
  "accordatura2.c.privacy.eViolazione": "It is a breach",
  "accordatura2.c.privacy.nonEViolazione": "It is not a breach",
  "accordatura2.c.privacy.homeDaValutare": "Incidents to assess",
  "accordatura2.c.privacy.valutaOra": "Assess the incidents",
  "accordatura2.c.privacy.incidenteTitolo": "Incident involving personal data, to assess",
  "accordatura2.c.privacy.incidenteDaValutare":
    "The DPO still has to decide whether this is a personal data breach. Until then there is no deadline.",
  "accordatura2.c.privacy.status.to_assess": "To assess",
  "accordatura2.c.privacy.status.none": "Not a breach",
  "accordatura2.c.privacy.notifToAssess": "<f>Incident involving personal data</f>: assess whether it is a breach",
} satisfies Translation<typeof it>;
