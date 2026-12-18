// Reads per module: notes and notices when a register is partly visible or does not open.
import type { Translation } from "../types";
import type it from "../it/letture-modulo";

export default {
  "letture.risks.partial":
    "You only see the risks that concern you: those you own, those you reported and those linked to the projects you manage. The full register is for those with the “View risks” permission.",
  "letture.incidents.partial":
    "You only see the incidents you follow or reported. The full list is for people with the “View incidents” permission.",
  "letture.vulns.partial":
    "You only see the vulnerabilities assigned to you and those of the teams you lead. The full list is for those with the “View vulnerabilities” permission.",
  "letture.vulns.tab.followed": "The ones you follow",
  "letture.vulns.tab.teamExceptions": "Your team's exceptions and plans",
  "letture.vulns.exceptions.team":
    "Here are the exceptions and remediation plans that concern the teams you lead: what was accepted, why and until when.",
  "letture.tab.denied": "This section opens with the “{perm}” permission. Ask your organization's administrator.",
  "letture.perm.risk": "View risks",
  "letture.perm.incident": "View incidents",
  "letture.perm.provider": "View providers and contracts",
  "letture.perm.vuln": "View vulnerabilities",
  "letture.link.noAccess": "no access to the details",
  "letture.link.noAccessAria": "{key}: you see it in brief, you are not allowed to open it",
  "letture.role.kept.title": "This role kept four read permissions",
  "letture.role.kept.body":
    "Risks, incidents, providers with their contracts and vulnerabilities now have one read permission each. Roles created by your organization kept all four, so that nothing was taken away: check whether this role really needs them and remove the others.",
  "letture.role.kept.seen": "Seen",
  "letture.role.kept.badge": "to review",
  "letture.role.kept.summary": {
    one: "One role of your organization kept the read permissions for risks, incidents, providers and vulnerabilities. Open it and check whether it needs them:",
    other:
      "{count} roles of your organization kept the read permissions for risks, incidents, providers and vulnerabilities. Open them and check whether they need them:",
  },
} satisfies Translation<typeof it>;
