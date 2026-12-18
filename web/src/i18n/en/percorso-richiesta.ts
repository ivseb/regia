import type { Translation } from "../types";
import type it from "../it/percorso-richiesta";

export default {
  "percorso.richiesta.title": "Path",
  "percorso.richiesta.titleImpact": "Path of the impact",
  "percorso.richiesta.process": "Process “{name}”",
  "percorso.richiesta.ofRequest": "Part of request {key}",
  "percorso.richiesta.loadError": "The path could not be loaded.",
  "percorso.richiesta.phases": "Process stages",
  "percorso.richiesta.phase.done": "done",
  "percorso.richiesta.phase.current": "current stage",
  "percorso.richiesta.phase.next": "to do",

  // What do I do now
  "percorso.richiesta.now.title": "What do I do now",
  "percorso.richiesta.now.mine": "Up to you",
  "percorso.richiesta.now.wait": "Nothing for you to do right now",
  "percorso.richiesta.now.nothing": "Nothing for you to do: nothing is waiting.",
  "percorso.richiesta.now.nudge": "You can send a reminder or withdraw the approval",
  "percorso.richiesta.todo.decide": "You need to decide the approval “{detail}”.",
  "percorso.richiesta.todo.compile_review": "You need to fill in the {detail} review ({key}).",
  "percorso.richiesta.todo.exam_review": "You need to examine the {detail} review ({key}) of team {who}.",
  "percorso.richiesta.todo.advance": "You can move the request on to the stage “{detail}”.",
  "percorso.richiesta.todo.unblock":
    "Something is still missing to move to “{detail}”: you find it at the top, under the step buttons.",
  "percorso.richiesta.todo.create_epic": "The impact is accepted but the team has no epic yet: you can create it.",
  "percorso.richiesta.todo.wait_approval": "You are waiting for the approval “{detail}” by {who}.",
  "percorso.richiesta.todo.nudge_approval":
    "The approval “{detail}” is waiting for {who}: if it is late you can send a reminder, if it is no longer needed you can withdraw it.",
  "percorso.richiesta.todo.wait_review": {
    one: "You are waiting for {count} review: up to {who}.",
    other: "You are waiting for {count} reviews: up to {who}.",
  },
  "percorso.richiesta.todo.wait_reviewAnon": {
    one: "You are waiting for {count} review.",
    other: "You are waiting for {count} reviews.",
  },
  "percorso.richiesta.todo.wait_team": {
    one: "You are waiting for {count} impact: up to team {who}.",
    other: "You are waiting for {count} impacts: up to teams {who}.",
  },
  "percorso.richiesta.todo.wait_teamAnon": {
    one: "You are waiting for {count} impact.",
    other: "You are waiting for {count} impacts.",
  },
  "percorso.richiesta.todo.wait_work": {
    one: "The teams' work is under way: {count} story to go.",
    other: "The teams' work is under way: {count} stories to go.",
  },
  "percorso.richiesta.todo.wait_project":
    "The request waits for project {key}, now in “{detail}”: it moves on together with it, by itself.",
  "percorso.richiesta.todo.nothing": "Nothing for you to do: nothing is waiting.",
  "percorso.richiesta.todo.project_cancelled":
    "The project of this request was cancelled: you decide what to do with it, with the steps at the top of the page.",
  "percorso.richiesta.todo.project_cancelled_wait":
    "The project of this request was cancelled: whoever governs demand decides what to do with it.",
  "percorso.richiesta.act.decide": "Go to the decision",
  "percorso.richiesta.act.compile_review": "Open the review",
  "percorso.richiesta.act.exam_review": "Open the review",
  "percorso.richiesta.act.advance": "Go to the moves",
  "percorso.richiesta.act.unblock": "See what is missing",
  "percorso.richiesta.act.create_epic": "Open the plan",
  "percorso.richiesta.act.wait_approval": "Open the approvals",
  "percorso.richiesta.act.nudge_approval": "Open the approvals",
  "percorso.richiesta.act.wait_review": "Open the reviews",
  "percorso.richiesta.act.wait_team": "Open the plan",
  "percorso.richiesta.act.wait_work": "Open the plan",
  "percorso.richiesta.act.wait_project": "Open the project",

  // Who is involved
  "percorso.richiesta.involved.title": "Who is involved",
  "percorso.richiesta.involved.reviews": "Reviews",
  "percorso.richiesta.involved.reviewsCount": "{open} open, {closed} closed",
  "percorso.richiesta.involved.reviewsNone": "No review requested so far.",
  "percorso.richiesta.involved.mandatory": "mandatory",
  "percorso.richiesta.involved.open": "open",
  "percorso.richiesta.involved.closed": "closed",
  "percorso.richiesta.involved.approvals": "Approvals",
  "percorso.richiesta.involved.approvalsNone": "No approval waiting.",
  "percorso.richiesta.involved.approval": "“{stage}”: {done} of {all}, waiting for {who}",
  "percorso.richiesta.involved.impacts": "Impacts by team",
  "percorso.richiesta.involved.impactsNone": "No impact: no team has been brought in for work.",
  "percorso.richiesta.involved.noTeam": "no team",

  // The work
  "percorso.richiesta.work.title": "The work that comes out of it",
  "percorso.richiesta.work.request": "Request",
  "percorso.richiesta.work.impacts": "Impacts",
  "percorso.richiesta.work.epics": "Team epics",
  "percorso.richiesta.work.stories": "Stories closed",
  "percorso.richiesta.work.none":
    "When a team accepts an impact, an epic is born in its space and the progress of its stories shows up here.",
  "percorso.richiesta.work.progress": "{done} of {total} stories closed ({percent}%)",
  "percorso.richiesta.work.noStories": "no stories yet",
  "percorso.richiesta.work.epic": "Epic {key} · team {team}",

  // What happens next
  "percorso.richiesta.next.title": "What happens next",
  "percorso.richiesta.next.closed": "The request is concluded: there are no more moves.",
  "percorso.richiesta.next.none": "From this stage there are no moves you can see.",
  "percorso.richiesta.next.to": "Next stage: {name}",
  "percorso.richiesta.next.mine": "You can do it",
  "percorso.richiesta.next.notMine": "Someone with the required role does it",
  "percorso.richiesta.next.ready": "Nothing blocks the move.",
  "percorso.richiesta.next.blockedBy": "To move on you need:",
  "percorso.richiesta.next.waitReviews": {
    one: "{count} mandatory review closed ({who})",
    other: "{count} mandatory reviews closed ({who})",
  },
  "percorso.richiesta.next.waitReviewsAnon": {
    one: "{count} mandatory review closed",
    other: "{count} mandatory reviews closed",
  },
  "percorso.richiesta.next.waitApproval": "the approval of {who}",
  "percorso.richiesta.next.others": "Other possible moves: {names}",
  "percorso.richiesta.next.rulesLabel": "Rules that fire on entering “{phase}”",
  "percorso.richiesta.next.noRules": "Entering the stage no rule fires.",
  "percorso.richiesta.rule.open_review": "the {name} review opens",
  "percorso.richiesta.rule.assign_role": "the role {role} is assigned",
  "percorso.richiesta.rule.create_epic": "the team epic is created",
  "percorso.richiesta.rule.other": "the rule “{rule}” fires",
  "percorso.richiesta.rule.when": "if {when}",
  "percorso.richiesta.rule.whenYes": "with today's data: yes",
  "percorso.richiesta.rule.whenNo": "with today's data: no",
  "percorso.richiesta.rule.perImpact": "for each impact that matches: {when}",
} satisfies Translation<typeof it>;
