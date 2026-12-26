import type { Translation } from "../types";
import type it from "../it/discovery-reach";

export default {
  "discovery.reach": "What this work touches",
  "discovery.reach.hint":
    "Regia follows the links recorded in Architecture, looks at the code of each application and says which ones need to change.",
  "discovery.reach.start": "See what it touches",
  "discovery.reach.what": "What changes",
  "discovery.reach.whatHint":
    "One sentence is enough: for example a new piece of data, who writes it and who must see it.",
  "discovery.reach.from": "Which applications it starts from",
  "discovery.reach.fromHint": "The ones where the change begins, five at most. Regia finds the others.",
  "discovery.reach.preview": {
    one: "There is one application on the way. Regia can read the code of {code}.",
    other: "There are {count} applications on the way. Regia can read the code of {code}.",
  },
  "discovery.reach.noCode":
    "Regia cannot read the code of these applications. You can turn it on in DevSecOps, on the application page.",
  "discovery.reach.alone":
    "In Architecture no application is linked to the starting one: Regia will look at that one only.",
  "discovery.reach.hidden": {
    one: "There is another application on the way that you cannot see.",
    other: "There are {count} more applications on the way that you cannot see.",
  },
  "discovery.reach.more": "The path goes on beyond these: Regia stops at the first twenty.",
  "discovery.reach.consent":
    "The sentence, the links and the parts of code needed go to the AI service. The whole group sees the result, with file names. It takes a few minutes, and you can do something else meanwhile.",
  "discovery.reach.go": "Look in the code",
  "discovery.reach.progress": "{seen} of {count} checked.",
  "discovery.reach.toChange": { one: "{count} to change", other: "{count} to change" },
  "discovery.reach.count": {
    one: "One application checked: {change} to change, {ask} to ask about.",
    other: "{count} applications on the way: {change} to change, {ask} to ask about, {unread} without readable code.",
  },
  "discovery.reach.map": "Applications on the way",
  "discovery.reach.isStart": "It starts here",
  "discovery.reach.change": "To change",
  "discovery.reach.same": "Stays as it is",
  "discovery.reach.ask": "To ask about",
  "discovery.reach.unread": "Code not read",
  "discovery.reach.askTeam": "Ask {team}.",
  "discovery.reach.why": "What happens today",
  "discovery.reach.whyOf": "What happens today in {name}",
  "discovery.reach.links": "Where the path breaks",
  "discovery.reach.linksHint":
    "In the code these applications talk to each other, but the link is missing in Architecture. Until it is there, Regia does not follow that path.",
  "discovery.reach.link": "{app} and {with}",
  "discovery.reach.linkAdd": "Add to Architecture",
  "discovery.reach.linkHow": "What kind of link it is",
  "discovery.reach.linkChoose": "Choose…",
  "discovery.reach.linkAdded": "Added to Architecture",
  "discovery.reach.linkUnknown": "There is no application with this name in Architecture.",
  "discovery.reach.linkAsk": "Whoever looks after Architecture can add it.",
  "discovery.reach.linkAgain": "You added a link: run the search again to follow that path too.",
  "discovery.reach.incomplete": "The list may be incomplete: a link is missing in Architecture, see below.",
  "discovery.reach.skipped": {
    one: "One more application with code was not compared: a missing link could be there.",
    other: "{count} more applications with code were not compared: a missing link could be there.",
  },
  "discovery.reach.decide": "To decide before starting",
  "discovery.reach.versions": "Which version of the code I read",
  "discovery.reach.again": "Run the search again",
  "discovery.reach.send": {
    one: "Propose as an impact the application to change found with “{question}”",
    other: "Propose as impacts the {count} applications to change found with “{question}”",
  },
  "discovery.reach.sendHint": "Whoever analyses the request confirms or removes them.",
} satisfies Translation<typeof it>;
