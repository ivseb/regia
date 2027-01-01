import { daysSince } from "../../lib/dates";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { Markdown } from "../../components/markdown";
import { reportApi, type PortalRequest } from "../../api/reportApi";
import { ErrorNote, SectionTitle, ago, date } from "../../components/ui";
import { useT } from "../../i18n/react";

/** «Sollecita»: un avviso a chi segue la richiesta, con un messaggio facoltativo, al massimo uno al giorno. */
function NudgeBox({ r, onDone }: { r: PortalRequest; onDone: () => void }) {
  const t = useT();
  const n = r.nudge!;
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const m = useMutation({
    mutationFn: () => reportApi.nudge(r.key, text.trim()),
    onSuccess: () => {
      setOpen(false);
      setText("");
      onDone();
    },
  });
  if (n.last && daysSince(n.last) === 0)
    return (
      <p className="m-0 text-[12.5px] text-muted" data-testid="sollecito-fatto">
        {t("portal.nudge.done", { when: ago(n.last) })}
      </p>
    );
  if (!open) {
    return (
      <button
        type="button"
        className="btn min-h-[44px] self-start md:min-h-0"
        onClick={() => setOpen(true)}
        data-testid="sollecita-apri"
      >
        {t("portal.nudge.button")}
      </button>
    );
  }
  return (
    <form
      className="flex flex-col gap-2 border-l-2 border-flag pl-3"
      aria-label={t("portal.nudge.title")}
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate();
      }}
    >
      <h3 className="m-0 text-[14px] font-semibold">{t("portal.nudge.title")}</h3>
      <p className="m-0 text-[13px]">{t("portal.nudge.what", { who: n.to.join(", ") })}</p>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("portal.nudge.message")}</span>
        <textarea className="field min-h-16" maxLength={1000} value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary min-h-[44px] md:min-h-0" disabled={m.isPending}>
          {t("portal.nudge.confirm")}
        </button>
        <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setOpen(false)}>
          {t("requesterWithdrawal.cancel")}
        </button>
      </div>
      <ErrorNote error={m.error} />
    </form>
  );
}

export function PortalRequestAside({
  r,
  choosesSponsor,
  onNudge,
}: {
  r: PortalRequest;
  choosesSponsor: boolean;
  onNudge: () => void;
}) {
  const t = useT();
  const awaited = r.category !== "done" && r.category !== "cancelled" && r.path[0]?.state !== "current";
  return (
    <aside className="flex flex-col gap-6" aria-label={t("work.portal.summary")}>
      {/* «La prenderà in carico» vale solo tra l'invio e la conclusione: in bozza e a cose fatte non c'è nessuno da aspettare. */}
      {(r.followed_by.length > 0 || r.sponsor_note || awaited) && (
        <section className="flex flex-col gap-2">
          <SectionTitle>{t("work.portal.followers")}</SectionTitle>
          {r.sponsor_note && (
            <p className="m-0 text-[12.5px] text-muted" data-testid="sponsor-note">
              {r.sponsor_note}
              {choosesSponsor && ` ${t("portal.return.sponsorYou")}`}
            </p>
          )}
          {r.followed_by.length === 0 ? (
            awaited && <p className="m-0 text-[12.5px] text-muted">{t("work.portal.noFollowers")}</p>
          ) : (
            <dl className="m-0 flex flex-col">
              {r.followed_by.map((p, i) => (
                <div key={i} className="flex flex-col border-b border-hair py-1.5">
                  <dt className="text-[12px] text-muted">{p.role}</dt>
                  <dd className="m-0 font-semibold">{p.name}</dd>
                  {p.group && p.contacts.length > 0 && (
                    <dd className="m-0 mt-0.5 text-[12px] text-muted">{t("portal.chiarimento.followers.group")}</dd>
                  )}
                  {p.contacts.map((c, j) => (
                    <dd key={j} className="m-0 text-[13px] break-words">
                      {p.group && <span>{c.name} · </span>}
                      {c.email ? (
                        <a
                          href={`mailto:${c.email}`}
                          className="text-accent underline"
                          aria-label={t("portal.chiarimento.followers.write", { name: c.name })}
                        >
                          {c.email}
                        </a>
                      ) : (
                        <span className="text-muted">{p.group ? t("portal.chiarimento.followers.noEmail") : ""}</span>
                      )}
                    </dd>
                  ))}
                </div>
              ))}
            </dl>
          )}
          {r.nudge && <NudgeBox r={r} onDone={onNudge} />}
        </section>
      )}
      <section className="flex flex-col gap-2">
        <SectionTitle>{t("work.portal.data")}</SectionTitle>
        <dl className="m-0 flex flex-col text-[13px]">
          {[
            [t("work.portal.code"), r.key],
            [t("work.portal.type"), r.type_name],
            [t("work.portal.opened"), date(r.created_at)],
            [t("work.portal.updatedLabel"), ago(r.updated_at)],
            ...r.data.map((x) => [x.label, x.value]),
          ].map(([k, v]) => (
            <div key={k} className="grid grid-cols-[110px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
              <dt className="text-muted">{k}</dt>
              <dd className="m-0 break-words">{v.includes("**") ? <Markdown text={v} /> : v}</dd>
            </div>
          ))}
        </dl>
      </section>
      <Link to="/portal" className="text-[12.5px] text-accent underline max-md:py-2">
        {t("work.portal.allMine")}
      </Link>
    </aside>
  );
}
