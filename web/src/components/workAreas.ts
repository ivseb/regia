import type { Key } from "../i18n/core";

/** Le aree di lavoro nell'ordine del menu, con il nome che hanno lì (le chiavi sono quelle di rbac.MenuAreas). */
export const WORK_AREAS: [string, Key][] = [
  ["demand", "shell.nav.section.demand"],
  ["projects", "shell.nav.section.projects"],
  ["delivery", "roles.menu.boards"],
  ["testing", "testing.nav.menu"],
  ["releases", "shell.nav.rilasci"],
  ["grc", "shell.colors.section.grc"],
  ["devsecops", "shell.nav.devsecops"],
  ["documents", "shell.nav.documents"],
  ["architecture", "shell.nav.architecture"],
];
