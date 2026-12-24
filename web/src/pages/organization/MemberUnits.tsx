// Scheda della persona: le unità di cui fa parte, la principale per prima.
import type { AdminMember } from "../../api/adminApi";
import { SectionTitle } from "../../components/ui";
import { Tag } from "../../components/adminUi";
import { useT } from "../../i18n/react";

export function MemberUnits({ units }: { units: AdminMember["units"] }) {
  const t = useT();
  if (units.length === 0) return null;
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("organization.person.units")}</SectionTitle>
      <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0">
        {units.map((u) => (
          <li key={u.id} className="flex items-center gap-1.5">
            <span>{u.name}</span>
            <span className="text-[12px] text-muted">{t(`budget.org.kind.${u.kind}` as "budget.org.kind.team")}</span>
            {u.primary && <Tag tone="muted">{t("organization.person.primary")}</Tag>}
          </li>
        ))}
      </ul>
    </section>
  );
}
