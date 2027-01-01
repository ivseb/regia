import { moduleOn } from "../../modules";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { type TodoReport, type TodoWeek } from "../../api/todoApi";
import { Card, CardRow, Chip, Section, SECTION_ID, useRefreshTodo } from "./TodoParts";
import { tempoApi, totalText, weekLabel } from "../../api/tempoApi";
import { CorrectWeek } from "./TodoWeekCorrection";
import { DecideWeek } from "./TodoWeekDecision";

export function TimeAndReports({ weeks, reports }: { weeks: TodoWeek[]; reports: TodoReport[] }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const hoursOn = moduleOn(useMe().data, "timesheet");
  const [note, setNote] = useState("");
  // Dopo «Invia» la riga sparisce: resta scritto a chi è andata la settimana, con «Annulla» (ritira l'invio).
  const [sent, setSent] = useState<{ week: string; who: string } | null>(null);
  const submit = useMutation({
    mutationFn: (w: TodoWeek) => tempoApi.submit(w.week),
    onSuccess: (ts, w) => {
      setNote("");
      setSent({ week: w.week, who: ts.submit_to?.join(", ") || t("work.timesheet.approverFallback") });
      refresh();
    },
  });
  const undo = useMutation({
    mutationFn: (week: string) => tempoApi.withdraw(week),
    onSuccess: () => {
      setSent(null);
      setNote(t("todo.time.sendUndone"));
      refresh();
    },
  });
  return (
    <Section
      id={SECTION_ID.time}
      title={t(hoursOn ? "todo.sec.time" : "todo.sec.reports")}
      count={weeks.length + reports.length}
      keep={!!note || !!sent}
      hint={t(hoursOn ? "todo.hint.time" : "todo.hint.reports")}
    >
      <li className="list-none" role="status">
        {note && <span className="text-ok">{note}</span>}
        {sent && (
          <span className="flex flex-wrap items-center gap-2" data-testid="settimana-inviata">
            <span className="text-ok">{t("todo.time.sentTo", { week: weekLabel(sent.week), who: sent.who })}</span>
            <button type="button" className="btn py-1" disabled={undo.isPending} onClick={() => undo.mutate(sent.week)}>
              {t("todo.time.undoSend")}
            </button>
          </span>
        )}
      </li>
      {weeks.map((w) => (
        <Card key={`${w.kind}-${w.member_id ?? "me"}-${w.week}`} label={weekLabel(w.week)}>
          <CardRow
            main={
              <>
                <span className="text-[15px] font-semibold">
                  {w.kind === "submit"
                    ? t("todo.time.submit", { week: weekLabel(w.week), time: totalText(w.minutes) })
                    : w.kind === "correction"
                      ? t("todo.time.correction", {
                          member: w.member ?? "",
                          week: weekLabel(w.week),
                          reason: w.reason ?? "",
                        })
                      : t("todo.time.approve", {
                          member: w.member ?? "",
                          week: weekLabel(w.week),
                          time: totalText(w.minutes),
                        })}
                </span>
              </>
            }
            actions={
              w.kind === "submit" && (
                <div className="flex flex-wrap gap-2">
                  <button className="btn btn-primary" disabled={submit.isPending} onClick={() => submit.mutate(w)}>
                    {t("todo.time.sendButton")}
                  </button>
                  <Link to="/time" search={{ week: w.week }} className="btn btn-quiet no-underline">
                    {t("todo.time.open")}
                  </Link>
                </div>
              )
            }
          />
          {w.kind === "approve" && <DecideWeek week={w} onDone={setNote} />}
          {w.kind === "correction" && <CorrectWeek week={w} onDone={setNote} />}
        </Card>
      ))}
      {reports.map((r) => (
        <Card key={r.id} label={r.key}>
          <CardRow
            main={
              <>
                <div className="flex flex-col gap-0.5">
                  <span className="flex flex-wrap items-baseline gap-x-2.5">
                    <Link
                      to="/e/$key"
                      params={{ key: r.key }}
                      search={{ tab: "status" }}
                      className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
                    >
                      {r.key}
                    </Link>
                    <Link
                      to="/e/$key"
                      params={{ key: r.key }}
                      search={{ tab: "status" }}
                      className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline"
                    >
                      {t("todo.report.title", { title: r.title })}
                    </Link>
                  </span>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <Chip tone={r.late ? "danger" : ""}>
                    {r.late
                      ? t("todo.report.late", { date: fmtDate(r.due) })
                      : t("todo.report.due", { date: fmtDate(r.due) })}
                  </Chip>
                  {r.draft && <Chip>{t("todo.report.draft")}</Chip>}
                </div>
              </>
            }
            actions={
              <Link
                to="/e/$key"
                params={{ key: r.key }}
                search={{ tab: "status" }}
                className="btn self-start no-underline"
              >
                {r.draft ? t("todo.report.continue") : t("todo.report.write")}
              </Link>
            }
          />
        </Card>
      ))}
      <li className="list-none">
        <ErrorNote error={submit.error ?? undo.error} />
      </li>
    </Section>
  );
}
