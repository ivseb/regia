import type { Translation } from "../types";
import type it from "../it/roles-menu";

export default {
  "roles.menu.title": "What they find in the menu",
  "roles.menu.help":
    "The areas people with this role work on. Nothing disappears: the rest is found with search or with “Show the whole menu”. People with several roles, in a team or sitting on a body also see the areas of those. Permissions don't change.",
  "roles.menu.boards": "Boards and backlog",
  "roles.menu.proposed": "This is what Regia suggests: it follows the role's permissions.",
  "roles.menu.chosen": "Your organization chose this.",
  "roles.menu.reset": "Back to the suggestion",
} satisfies Translation<typeof it>;
