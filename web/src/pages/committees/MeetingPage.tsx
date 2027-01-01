import { CabContext, cabSession, useMeetingApi } from "../../api/cabSessionApi";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { MeetingDetail, MeetingStatus } from "../../api";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import type { MeetingMore } from "../../api/committeesApi";
import { MeetingPack } from "./MeetingPack";
import { MeetingCancelled, MeetingActions, MeetingPanel } from "./MeetingActions";
import { ConflictsRecap, pointsWithConflict } from "./AgendaItemContext";
import { ScopeHeader, groupByPurpose, showHeads } from "../cab/AgendaByPurpose";
import { MeetingBookingsList } from "../agenda/MeetingBookingsList";
import { MEETING_STATUS } from "./calendar/calendarParts";
import { AgendaRow } from "./AgendaRow";
import { Proposals } from "./MeetingProposals";
import { Attendance, meetingStarted } from "./MeetingAttendance";
import { Minutes } from "./MeetingMinutes";

const STEPS: MeetingStatus[] = ["planned", "convened", "held", "minuted"];

const pad = (n: number) => String(n).padStart(2, "0");

export function dayTime(iso: string): string {
  const d = new Date(iso);
  return `${fmtDate(d, { weekday: "short", day: "numeric", month: "short" })} · ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function MeetingPage({ id, cab = false }: { id: string; cab?: boolean }) {
  return (
    <CabContext.Provider value={cab}>
      <Session id={id} cab={cab} />
    </CabContext.Provider>
  );
}

function Session({ id, cab }: { id: string; cab: boolean }) {
  const t = useT();
  const portfolioApi = useMeetingApi();
  const qc = useQueryClient();
  const memberId = useMe().data?.active_tenant?.member_id;
  const key = ["meeting", id, ...(cab ? ["cab"] : [])];
  const mt = useQuery({ queryKey: key, queryFn: () => portfolioApi.meeting(id) });
  const [mode, setMode] = useState<"" | "edit" | "start" | "cancel">("");
  const set = (m: MeetingDetail) => {
    qc.setQueryData(key, m);
    qc.invalidateQueries({ queryKey: ["cab-file"] });
    qc.invalidateQueries({ queryKey: ["cab-inbox"] });
    qc.invalidateQueries({ queryKey: ["to-ratify"] });
    qc.invalidateQueries({ queryKey: ["change"] });
    qc.invalidateQueries({ queryKey: ["todo"] });
    qc.invalidateQueries({ queryKey: ["meetings"] });
    qc.invalidateQueries({ queryKey: ["bodies"] });
    qc.invalidateQueries({ queryKey: ["search"] });
    qc.invalidateQueries({ queryKey: ["inbox"] });
    qc.invalidateQueries({ queryKey: ["element"] });
  };
  const status = useMutation({ mutationFn: (s: MeetingStatus) => portfolioApi.meetingStatus(id, s), onSuccess: set });
  const compose = useMutation({ mutationFn: () => cabSession.compose(id), onSuccess: set });
  if (mt.error)
    return (
      <div className="p-4 md:p-7">
        <ErrorNote error={mt.error} />
      </div>
    );
  if (!mt.data) return null;
  const m: MeetingMore = mt.data;
  const d = new Date(m.scheduled_at);
  const when = t("work.governance.when", {
    date: fmtDate(d, { weekday: "long", day: "numeric", month: "long", year: "numeric" }),
    time: `${pad(d.getHours())}:${pad(d.getMinutes())}`,
  });
  const officer = !!memberId && (memberId === m.chair_id || memberId === m.secretary_id);
  const attendee = m.attendance.find((a) => a.member_id === memberId);
  const idx = STEPS.indexOf(m.status);
  const decided = m.items.filter((i) => i.outcome).length;
  const started = meetingStarted(m);
  const canAddItems = m.can_manage && m.status !== "minuted" && m.status !== "cancelled";

  return (
    <>
      <PageHeader
        path={t("work.governance.meetingPath", { body: m.body.toLowerCase() })}
        title={m.title.trim() || `${m.body} · ${dayTime(m.scheduled_at).split(" · ")[0]}`}
        actions={
          <MeetingActions
            m={m}
            mode={mode}
            setMode={setMode}
            convene={() => status.mutate("convened")}
            pending={status.isPending}
          />
        }
      />
      <div className="flex flex-col gap-1.5 px-4 md:px-7">
        <p className="m-0 flex flex-wrap gap-x-3 text-[13px]">
          <span className="first-letter:uppercase">{when}</span>
          {m.location && <span className="text-muted">{m.location}</span>}
          {m.link && (
            <a href={m.link} target="_blank" rel="noreferrer noopener" className="text-accent">
              {t("work.governance.linkText")}
            </a>
          )}
        </p>
        {m.status === "cancelled" ? (
          <>
            <span className="font-semibold text-danger">{t("work.governance.canceledTitle")}</span>
            <MeetingCancelled m={m} />
          </>
        ) : (
          <span
            className="flex max-w-xl flex-col gap-1"
            aria-label={t("work.governance.statusAria", { status: t(MEETING_STATUS[m.status]) })}
          >
            <span className="flex gap-0.5" aria-hidden="true">
              {STEPS.map((s, i) => (
                <span key={s} className={`h-1.5 flex-1 ${i < idx ? "bg-fg" : i === idx ? "bg-accent" : "bg-hair"}`} />
              ))}
            </span>
            <span className="flex text-[11.5px]">
              {STEPS.map((s, i) => (
                <span key={s} className={`flex-1 ${i === idx ? "font-semibold text-accent" : "text-muted"}`}>
                  {t(MEETING_STATUS[s])}
                </span>
              ))}
            </span>
          </span>
        )}
        {cab && (
          <section
            data-testid="cab-role"
            className="my-2 flex min-w-0 flex-col gap-1 rounded-lg bg-sel p-3 text-sm [overflow-wrap:anywhere]"
          >
            <strong>
              {m.status === "minuted" || m.status === "cancelled"
                ? t("scale.past")
                : m.can_decide
                  ? t(officer ? "scale.official" : "scale.asAdmin")
                  : t(attendee?.voting ? "scale.voter" : "scale.reader")}
            </strong>
            <div>
              {t("work.governance.chair")} · {m.chair || t("scale.unspecified")}
              {m.secretary && "  ·  " + t("work.governance.secretary") + " · " + m.secretary}
            </div>
            {m.status === "held" && (
              <span>{t("scale.attendance", { count: m.quorum.present, required: m.quorum.required })}</span>
            )}
            {(m.status === "planned" || m.status === "convened") && <span>{t("scale.before")}</span>}
          </section>
        )}
        {cab && (
          <div className="flex flex-wrap items-center gap-3">
            <Link to="/change/cab">{t("releases.desk.cab")}</Link>
            {m.can_manage && (m.status === "planned" || m.status === "convened") && (
              <button className="btn" disabled={compose.isPending} onClick={() => compose.mutate()}>
                {t("releases.desk.compose")}
              </button>
            )}
            {m.status === "held" && !m.quorum.reached && (
              <span className="text-flag">{t("releases.desk.noQuorum")}</span>
            )}
            <ErrorNote error={compose.error} />
          </div>
        )}
        {(m.status === "planned" || m.status === "convened") && m.quorum.unreachable && (
          <p className="m-0 text-flag" role="status">
            {t("separation.quorum.meetingUnreachable", { voting: m.quorum.voting, required: m.quorum.required })}
          </p>
        )}
        <ErrorNote error={status.error} />
        <MeetingPanel
          key={`${m.scheduled_at}|${m.title}|${m.location}|${m.link}`}
          m={m}
          mode={mode}
          setMode={setMode}
          onDone={set}
        />
      </div>
      <div className="flex flex-wrap gap-x-10 gap-y-7 px-4 py-6 md:px-7">
        <div className="flex min-w-0 flex-[999_1_520px] flex-col gap-6">
          <section className="flex flex-col gap-2">
            <SectionTitle
              aside={
                started &&
                m.items.length > 0 && (
                  <span className="font-mono text-[12px] text-muted tabular">
                    {t("work.governance.decidedCount", { decided, total: m.items.length })}
                  </span>
                )
              }
            >
              {t("work.governance.agenda")}
            </SectionTitle>
            {m.items.length === 0 && !canAddItems && <p className="m-0 text-muted">{t("work.governance.noAgenda")}</p>}
            <ConflictsRecap items={m.items} />
            {/* Ordine del giorno composto: i punti stanno raggruppati per scopo. */}
            {(() => {
              const gruppi = groupByPurpose(m.items);
              return gruppi.map((g) => (
                <div key={g.purpose} className="flex flex-col">
                  {showHeads(gruppi) && <ScopeHeader purpose={g.purpose} count={g.items.length} />}
                  <ol className="m-0 flex list-none flex-col p-0">
                    {g.items.map((it, i) => (
                      <AgendaRow
                        key={it.element_id}
                        m={m}
                        it={it}
                        n={g.first + i}
                        onDone={set}
                        conflictCompact={pointsWithConflict(m.items) >= 2}
                      />
                    ))}
                  </ol>
                </div>
              ));
            })()}
            {canAddItems && <Proposals m={m} onDone={set} />}
          </section>
          {/* Si rilegge quando cambiano i punti o le decisioni. */}
          {!cab && m.items.length > 0 && m.status !== "cancelled" && (
            <MeetingPack key={`${m.items.length}|${decided}`} id={id} started={started} />
          )}
          {!cab && <MeetingBookingsList meetingId={id} />}
        </div>
        <div className="flex min-w-0 flex-[1_1_320px] flex-col gap-6">
          <Attendance m={m} onDone={set} />
          {/* Il verbale nasce da presenze e decisioni: prima dell'inizio, o a seduta annullata, non c'è niente da scrivere. */}
          {started && <Minutes m={m} onDone={set} />}
        </div>
      </div>
    </>
  );
}
