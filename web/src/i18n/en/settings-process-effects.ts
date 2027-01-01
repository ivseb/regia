// Traduzione inglese di it/settings-process-effects.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-process-effects";

export default {
  "settings.processEffects.archive.question": "Archive the process “{name}”?",
  "settings.processEffects.archive.unused": "New “{type}” items already don't use it: nothing changes.",
  "settings.processEffects.archive.rest": "New “{type}” items will follow “{rest}”.",
  "settings.processEffects.archive.someThenRest":
    "New “{type}” items will follow {some} if they meet its condition, otherwise “{rest}”.",
  "settings.processEffects.archive.someOnly":
    "New “{type}” items will follow {some} if they meet its condition. Items that don't meet it can't be created.",
  "settings.processEffects.archive.nobody":
    "No other process applies to “{type}”: new items will start without guided stages and without approvals.",
  "settings.processEffects.archive.started": {
    one: "The item already started with this process keeps following it.",
    other: "The {count} items already started with this process keep following it.",
  },
  "settings.processEffects.publish.question": "Publish v{version}?",
  "settings.processEffects.publish.loading": "Looking for items already started…",
  "settings.processEffects.publish.replaces": "{version} replaces {current} right away: new items follow it.",
  "settings.processEffects.publish.first": "{version} takes effect right away and applies to new items.",
  "settings.processEffects.publish.moves": {
    one: "1 item in “{phase}” moves from {from} to {version}.",
    other: "{count} items in “{phase}” move from {from} to {version}.",
  },
  "settings.processEffects.publish.movesTo": {
    one: "1 item in “{phase}” moves from {from} to {version}, in “{target}”.",
    other: "{count} items in “{phase}” move from {from} to {version}, in “{target}”.",
  },
  "settings.processEffects.publish.manual": {
    one: "1 item in “{phase}” ({from}) has to be moved by hand: {version} doesn't have that stage.",
    other: "{count} items in “{phase}” ({from}) have to be moved by hand: {version} doesn't have that stage.",
  },
  "settings.processEffects.publish.stay": {
    one: "1 other item already started continues with the version it started with.",
    other: "{count} other items already started continue with the version they started with.",
  },
  "settings.processEffects.publish.choose": "Choose a date, or what to do stage by stage",
  "settings.processEffects.publish.unsaved": "You changed the text: save the draft before publishing.",
} satisfies Translation<typeof it>;
