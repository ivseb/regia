// Nel percorso della richiesta: la guida della fase attuale e del processo, e l'avviso sobrio quando la
// richiesta è ancora su una versione del processo sostituita da una più nuova (docs/development/versions-in-force.md).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { pathApi, type PcGuide, type DependencyPath } from "../../api/requestPathApi";
import { guideHref } from "../processes/ProcessGuides";
import { ConfirmButton, MutError } from "../../components/adminUi";

function GuideLink({ g }: { g: PcGuide }) {
  const t = useT();
  const kind = t(`settings.versioni.guides.kind.${g.kind}`);
  const cls = "min-w-0 break-words text-accent no-underline hover:underline";
  return (
    <li className="flex min-w-0 flex-wrap items-baseline gap-x-2">
      <span className="text-[11.5px] text-muted">{kind}</span>
      {g.kind === "knowledge" ? (
        <Link to="/documents/$key" params={{ key: g.target }} className={cls}>
          {g.title}
        </Link>
      ) : (
        <a href={guideHref(g)} className={cls} target="_blank" rel="noopener noreferrer">
          {g.title}
        </a>
      )}
    </li>
  );
}

/** «Guida di questa fase»: le guide della fase attuale, poi quelle di tutto il processo. */
export function PathGuides({ p, phaseName }: { p: DependencyPath; phaseName: string }) {
  const t = useT();
  const inPhase = p.guides.filter((g) => g.phase !== null);
  const whole = p.guides.filter((g) => g.phase === null);
  if (!p.guides.length) return null;
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {inPhase.length > 0 && (
        <section aria-label={t("settings.versioni.percorso.guidePhase")} className="flex flex-col gap-1">
          <h3 className="label m-0">{t("settings.versioni.percorso.guidePhaseNamed", { phase: phaseName })}</h3>
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {inPhase.map((g) => (
              <GuideLink key={g.id} g={g} />
            ))}
          </ul>
        </section>
      )}
      {whole.length > 0 && (
        <section aria-label={t("settings.versioni.percorso.guideProcess")} className="flex flex-col gap-1">
          <h3 className="label m-0">{t("settings.versioni.percorso.guideProcess")}</h3>
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {whole.map((g) => (
              <GuideLink key={g.id} g={g} />
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

/** Avviso di versione deprecata: c'è un nuovo standard dal …, adegua. Una riga, nessun allarme. */
export function VersionNotice({ p }: { p: DependencyPath }) {
  const t = useT();
  const n = p.version_notice;
  if (!n) return null;
  return (
    <div role="note" className="flex min-w-0 flex-col gap-1 border-l-2 border-flag pl-3 text-[13px]">
      <span className="font-semibold">{t("settings.versioni.percorso.noticeTitle", { date: date(n.since) })}</span>
      <span className="text-muted">
        {t("settings.versioni.percorso.noticeBody", {
          process: n.process_name,
          version: n.version,
          current: n.current_version,
        })}
        {n.ends_at ? ` ${t("settings.versioni.percorso.noticeEnds", { date: date(n.ends_at) })}` : ""}
        {!n.phase_exists ? ` ${t("settings.versioni.percorso.noticePhase")}` : ""}
      </span>
      {n.can_migrate ? (
        <Link
          to="/processes/$key"
          params={{ key: n.process_key }}
          hash="migrazione"
          className="w-fit text-accent no-underline hover:underline"
        >
          {t("settings.versioni.percorso.noticeMigrate")}
        </Link>
      ) : (
        <span className="text-muted" data-testid="chiedi-responsabile">
          {n.owners?.length
            ? t("owners.noticeAskOwner", { who: n.owners.join(", ") })
            : t("settings.versioni.percorso.noticeAsk")}
        </span>
      )}
    </div>
  );
}

/** Richiesta ritirata (o annullata) in una fase senza uscita: chi amministra i processi aggiunge «Riprendi» da qui,
 * senza passare dall'editor; gli altri sanno a chi chiederlo. */
export function ResumeOffer({ p }: { p: DependencyPath }) {
  const t = useT();
  const qc = useQueryClient();
  const o = p.resume_offer;
  const [doneLabel, setDoneLabel] = useState<string | null>(null);
  const enable = useMutation({
    mutationFn: () => pathApi.enableResume(p.key),
    onSuccess: () => {
      setDoneLabel(o?.label ?? null);
      void qc.invalidateQueries({ queryKey: ["element"] });
    },
  });
  if (!o && doneLabel) {
    return (
      <div role="status" className="border-l-2 border-accent pl-3 text-[13px]">
        {t("settings.versioni.percorso.resumeDone", { label: doneLabel })}
      </div>
    );
  }
  if (!o) return null;
  const v = { process: o.process_name, phase: o.phase, label: o.label, to: o.to };
  return (
    <div role="note" className="flex min-w-0 flex-col gap-1.5 border-l-2 border-flag pl-3 text-[13px]">
      <span className="font-semibold">{t("settings.versioni.percorso.resumeTitle")}</span>
      <span className="text-muted">
        {o.ready ? t("settings.versioni.percorso.resumeReadyBody", v) : t("settings.versioni.percorso.resumeBody", v)}
      </span>
      {o.can_enable ? (
        <>
          <span className="text-muted">
            {o.ready
              ? t("settings.versioni.percorso.resumeReadyEffect", v)
              : `${t(o.roles.length ? "settings.versioni.percorso.resumeWho" : "settings.versioni.percorso.resumeWhoAll", v)} ${t("settings.versioni.percorso.resumeEffect", v)}`}
          </span>
          <div>
            <ConfirmButton
              label={
                o.ready ? t("settings.versioni.percorso.resumeMove") : t("settings.versioni.percorso.resumeEnable", v)
              }
              confirm={
                o.ready
                  ? t("settings.versioni.percorso.resumeMoveConfirm")
                  : t("settings.versioni.percorso.resumeConfirm", v)
              }
              pending={enable.isPending}
              onConfirm={() => enable.mutate()}
            />
          </div>
          <MutError errors={[enable.error]} />
        </>
      ) : (
        <span className="text-muted" data-testid="chiedi-responsabile">
          {o.owners?.length
            ? t("owners.resumeAskOwner", { who: o.owners.join(", ") })
            : t("settings.versioni.percorso.resumeAsk")}
        </span>
      )}
    </div>
  );
}
