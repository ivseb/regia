import type { ElementDetail } from "../../api";
import { Avatar } from "../../components/moduleIcon";
import { SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";

export function People({ detail, bare }: { detail: ElementDetail; bare?: boolean }) {
  const t = useT();
  if (detail.stakeholders.length === 0) return null;
  const list = (
    <dl
      className={`m-0 grid gap-y-1 ${bare ? "grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]" : "grid-cols-[140px_minmax(0,1fr)]"}`}
    >
      {detail.stakeholders.map((s) => (
        <div key={s.role + s.name} className="contents">
          <dt className="text-muted">{s.role_name}</dt>
          <dd className="m-0 flex min-w-0 items-start gap-1.5 break-words">
            {!s.group_id && <Avatar name={s.name} />}
            <span className="min-w-0 pt-0.5">
              {s.name}
              {s.group_id ? <span className="text-muted"> {t("work.elementsections.group")}</span> : null}
            </span>
          </dd>
        </div>
      ))}
    </dl>
  );
  if (bare) return list;
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("work.elementsections.people")}</SectionTitle>
      {list}
    </section>
  );
}
