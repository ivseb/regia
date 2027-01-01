import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { type TodoReview } from "../../api/todoApi";
import { Card, CardRow, Chip, Section, SECTION_ID } from "./TodoParts";

export function Reviews({ items: all }: { items: TodoReview[] }) {
  const t = useT();
  // Le più in ritardo prima (a parità resta l'ordine di arrivo).
  const items = useMemo(() => [...all].sort((a, b) => Math.max(b.late_days, 0) - Math.max(a.late_days, 0)), [all]);
  return (
    <Section id={SECTION_ID.reviews} title={t("todo.sec.reviews")} count={items.length} hint={t("todo.hint.reviews")}>
      {items.map((r) => (
        <Card key={`${r.role}-${r.id}`} label={r.key}>
          <CardRow
            main={
              <>
                <span className="flex flex-wrap items-baseline gap-x-2.5">
                  <Link
                    to="/assessments/$key"
                    params={{ key: r.key }}
                    className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
                  >
                    {r.key}
                  </Link>
                  <Link
                    to="/assessments/$key"
                    params={{ key: r.key }}
                    className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline md:min-h-0"
                  >
                    {r.type_name}
                    {r.application ? ` · ${r.application}` : ""}
                  </Link>
                </span>
                <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span className="text-[12.5px] text-muted">
                    {r.request_key} {r.request_title} · {t("todo.review.team", { team: r.team })}
                  </span>
                  <span className="flex flex-wrap gap-1.5">
                    <Chip tone={r.role === "dispute" ? "flag" : ""}>
                      {r.role === "dispute"
                        ? t("todo.review.dispute")
                        : r.role === "compile"
                          ? t("todo.review.compile")
                          : t("todo.review.exam")}
                    </Chip>
                    {r.mandatory && <Chip tone="flag">{t("todo.review.mandatory")}</Chip>}
                    {r.required_missing > 0 && (
                      <Chip tone="flag">{t("todo.review.missing", { count: r.required_missing })}</Chip>
                    )}
                    {r.due_on && (
                      <Chip tone={r.late_days > 0 ? "danger" : ""}>
                        {t("todo.review.due", { date: fmtDate(r.due_on) })}
                      </Chip>
                    )}
                    {r.late_days > 0 && <Chip tone="danger">{t("todo.review.late", { count: r.late_days })}</Chip>}
                  </span>
                </span>
              </>
            }
            actions={
              <Link to="/assessments/$key" params={{ key: r.key }} className="btn touch-44 no-underline">
                {r.role === "dispute"
                  ? t("todo.review.openDispute")
                  : r.role === "compile"
                    ? t("todo.review.openCompile")
                    : t("todo.review.openExam")}
              </Link>
            }
          />
        </Card>
      ))}
    </Section>
  );
}
