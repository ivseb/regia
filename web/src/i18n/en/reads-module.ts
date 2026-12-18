// Traduzione inglese di it/reads-module.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/reads-module";

export default {
  "reads.risks.partial":
    "You only see the risks that concern you: those you own, those you reported and those linked to the projects you manage. The full register is for those with the “View risks” permission.",
  "reads.incidents.partial":
    "You only see the incidents you follow or reported. The full list is for people with the “View incidents” permission.",
  "reads.vulns.partial":
    "You only see the vulnerabilities assigned to you and those of the teams you lead. The full list is for those with the “View vulnerabilities” permission.",
  "reads.vulns.tab.followed": "The ones you follow",
  "reads.vulns.tab.teamExceptions": "Your team's exceptions and plans",
  "reads.vulns.exceptions.team":
    "Here are the exceptions and remediation plans that concern the teams you lead: what was accepted, why and until when.",
  "reads.tab.denied": "This section opens with the “{perm}” permission. Ask your organization's administrator.",
  "reads.perm.risk": "View risks",
  "reads.perm.incident": "View incidents",
  "reads.perm.provider": "View providers and contracts",
  "reads.perm.vuln": "View vulnerabilities",
  "reads.link.noAccess": "no access to the details",
  "reads.link.noAccessAria": "{key}: you see it in brief, you are not allowed to open it",
  "reads.role.kept.title": "This role kept four read permissions",
  "reads.role.kept.body":
    "Risks, incidents, providers with their contracts and vulnerabilities now have one read permission each. Roles created by your organization kept all four, so that nothing was taken away: check whether this role really needs them and remove the others.",
  "reads.role.kept.seen": "Seen",
  "reads.role.kept.badge": "to review",
  "reads.role.kept.summary": {
    one: "One role of your organization kept the read permissions for risks, incidents, providers and vulnerabilities. Open it and check whether it needs them:",
    other:
      "{count} roles of your organization kept the read permissions for risks, incidents, providers and vulnerabilities. Open them and check whether they need them:",
  },
} satisfies Translation<typeof it>;
