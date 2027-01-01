import { Link } from "@tanstack/react-router";
import { ago } from "../../components/ui";
import { useT } from "../../i18n/react";
import { type TodoVerify } from "../../api/todoApi";
import { Card, CardRow, Chip, Section, SECTION_ID } from "./TodoParts";

export function Verifications({ items }: { items: TodoVerify[] }) {
  const t = useT();
  return (
    <Section id={SECTION_ID.verify} title={t("todo.sec.verify")} count={items.length} hint={t("todo.hint.verify")}>
      {items.map((v) => (
        <Card key={v.requirement_id + v.impact_key} label={v.requirement_key}>
          <CardRow
            main={
              <>
                <span className="flex flex-wrap items-baseline gap-x-2.5">
                  <Link
                    to="/e/$key"
                    params={{ key: v.requirement_key }}
                    search={{ tab: "details" }}
                    className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
                  >
                    {v.requirement_key}
                  </Link>
                  <Link
                    to="/e/$key"
                    params={{ key: v.requirement_key }}
                    search={{ tab: "details" }}
                    className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline md:min-h-0"
                  >
                    {v.title}
                  </Link>
                </span>
                <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span className="text-[12.5px] text-muted">
                    {v.application} <span className="font-mono">{v.impact_key}</span> · {v.request_key}{" "}
                    {v.request_title}
                  </span>
                  <span className="flex flex-wrap gap-1.5">
                    {v.category && <Chip>{v.category}</Chip>}
                    {v.team && <Chip>{t("todo.review.team", { team: v.team })}</Chip>}
                    {v.implemented_by && <Chip>{t("todo.verify.by", { name: v.implemented_by })}</Chip>}
                    <Chip>{t("todo.verify.since", { ago: ago(v.since) })}</Chip>
                  </span>
                </span>
              </>
            }
            actions={
              <Link
                to="/e/$key"
                params={{ key: v.requirement_key }}
                search={{ tab: "details" }}
                className="btn touch-44 no-underline"
              >
                {t("todo.verify.open")}
              </Link>
            }
          />
        </Card>
      ))}
    </Section>
  );
}
