import type { Translation } from "../types";
import type it from "../it/campaign-approval";

// A single approval for the whole campaign.
export default {
  "campaign.approval.how": "How the requests that are in get approved",
  "campaign.approval.each": "Each request on its own",
  "campaign.approval.eachHelp": "Each one asks for its own signatures: the budget and the phase change.",
  "campaign.approval.together": "A single approval for all",
  "campaign.approval.togetherHelp": "The list is signed once: it covers the budgets and the phase change.",
  "campaign.approval.ask": "Approve them all together…",
  "campaign.approval.title": "A single approval for all",
  "campaign.approval.text":
    "Whoever decides reads the list of the requests that are in, with their money, and signs once. With a yes the budgets are approved for the decided amount and the requests move on without other signatures.",
  "campaign.approval.who": "Who signs",
  "campaign.approval.decider.body": "A body",
  "campaign.approval.decider.group": "A group",
  "campaign.approval.decider.member": "A person",
  "campaign.approval.decider.self": "I decide, now",
  "campaign.approval.selfHelp": "The requests start right away: the decision stays under your name.",
  "campaign.approval.nobody":
    "A deciding body is needed: create it in “Bodies and meetings”. Or ask someone who manages finance to do it for you.",
  "campaign.approval.moveTo": "After a yes the requests move to",
  "campaign.approval.moveHelp": "If that phase asks for an approval, this one already counts.",
  "campaign.approval.send": "Send for approval",
  "campaign.approval.decideNow": "Approve and start the requests",
  "campaign.approval.waits": "Waiting for approval by {who}.",
  "campaign.approval.askedBy": "Asked by {name}.",
  "campaign.approval.waitsHelp":
    "Until then the budgets of the requests that are in are not sent on their own. To reopen the campaign, withdraw this first.",
  "campaign.approval.decide": "Read and decide",
  "campaign.approval.rejected": "Not approved by {who}.",
  "campaign.approval.deferred": "Put off by {who}.",
  "campaign.approval.approvedBy": "Approved by {who} on {when}.",
  "campaign.approval.approved": "Approved on {when}.",
  "campaign.approval.effect": "The budgets of the requests that are in are approved.",
  "campaign.approval.effectMove":
    "The budgets of the requests that are in are approved and the move to “{phase}” is already decided.",
  "campaign.approval.left": {
    one: "{count} request is still waiting for something",
    other: "{count} requests are still waiting for something",
  },
  "campaign.approval.sum": {
    one: "{count} request, {amount} in {year}",
    other: "{count} requests, {amount} in {year}",
  },
  "campaign.approval.sumLater": {
    one: "{count} request, {amount} in {year} and {later} in later years",
    other: "{count} requests, {amount} in {year} and {later} in later years",
  },
  "campaign.approval.ofFund": "out of {budget} of “{fund}”.",
  "campaign.approval.ofYear": "out of {budget} of the year's budget.",
  "campaign.approval.out": {
    one: "{count} stays out; it asked for {amount}.",
    other: "{count} stay out; they asked for {amount}.",
  },
  "campaign.approval.colRequest": "Request",
  "campaign.approval.colLater": "Later years",
  "campaign.approval.restricted": "Restricted request",
  "campaign.approval.yes": "With a yes these budgets are approved, without other signatures.",
  "campaign.approval.yesMove":
    "With a yes these budgets are approved and the requests move to “{phase}”, without other signatures.",
  "campaign.approval.notif.approved": {
    one: "“{campaign}” is approved: {count} request has started",
    other: "“{campaign}” is approved: {count} requests have started",
  },
  "campaign.approval.notif.left": {
    one: "{count} is still waiting for something",
    other: "{count} are still waiting for something",
  },
  "campaign.approval.notif.refused": "“{campaign}” was not approved: {reason}",
} satisfies Translation<typeof it>;
