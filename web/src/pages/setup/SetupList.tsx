// L'unico elenco di «Inizia da qui»: il prossimo passo in evidenza, poi tutti gli altri con il loro stato e, sotto quello che
// le riguarda, le cose da sistemare trovate nei dati.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { modelKey, setupApi, type SetupState, type SetupStep, type StepKey } from "../../api/setupApi";
import { ErrorNote } from "../../components/ui";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { pathOn } from "../../modules";
import { useMe } from "../../shell";
import { SetupTrial } from "./SetupTrial";
import { AREA_STEP, currentSteps, ISSUE_LINK, SKIPPABLE, stepLink } from "./setupSteps";

const text = (key: StepKey, part: string) => `settings.setup.step.${key}.${part}` as Key;

/** Il pulsante dice che cosa si va a fare, non «Vai». */
const action = (st: SetupStep): Key =>
  st.reason ? (`settings.setup.reason.${st.reason}.action` as Key) : text(st.key, st.done ? "review" : "action");

export function SetupList({ state }: { state: SetupState }) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe().data;
  const [trial, setTrial] = useState(false);
  const onSuccess = (data: SetupState) => qc.setQueryData(["avvio"], data);
  const toggle = useMutation({
    mutationFn: (close: boolean) => (close ? setupApi.close() : setupApi.reopen()),
    onSuccess,
  });
  const skip = useMutation({
    mutationFn: (v: { step: StepKey; on: boolean }) => (v.on ? setupApi.review(v.step) : setupApi.unreview(v.step)),
    onSuccess,
  });
  // Se le incoerenze non arrivano, l'elenco funziona lo stesso.
  const path = useQuery({ queryKey: ["avvio", "percorso"], queryFn: setupApi.percorso, retry: false });
  const issuesOf = (step: StepKey) =>
    (path.data?.stages ?? [])
      .filter((stage) => AREA_STEP[stage.key] === step && !stage.not_needed)
      .flatMap((stage) => stage.issues)
      // I processi di partenza vanno bene così; i compiti scoperti li dice già il passo «Persone».
      .filter((is) => !["starter_process", "uncovered_roles"].includes(is.code) && pathOn(me, ISSUE_LINK[is.code].to));
  const s = currentSteps(me, state);
  const now = s.steps.find((st) => !st.done);
  const button = (st: SetupStep, primary = false) => {
    const cls = `btn no-underline ${primary ? "btn-primary" : ""}`;
    const label = `${t(action(st))}: ${t(text(st.key, "title"))}`;
    if (st.key === "trial")
      return (
        <button className={cls} onClick={() => setTrial(true)} aria-label={label}>
          {t(action(st))}
        </button>
      );
    const link = stepLink(st, state.start);
    return (
      <Link to={link.to as never} search={link.search as never} className={cls} aria-label={label}>
        {t(action(st))}
      </Link>
    );
  };
  const status = (st: SetupStep) => {
    if (st.skipped) return t("settings.setup.skipped");
    if (st.reason) return t(`settings.setup.reason.${st.reason}` as Key, { count: st.count, gaps: state.role_gaps });
    if (st.key === "start") {
      const s = state.start;
      if (s === "regulated" || s === "standard" || s === "team")
        return t("settings.setup.step.start.done", { name: t(`settings.avvio.start.${s}.title`) });
      if (state.model) return t("settings.setup.step.start.done", { name: t(modelKey(state.model, "nome")) });
      return t(s ? "settings.setup.step.start.empty" : text("start", st.done ? "none" : "todo"));
    }
    if (st.key === "trial" && st.done && st.count > 0) return t("settings.setup.step.trial.real");
    return t(text(st.key, st.done ? "done" : "todo"), { count: Math.max(0, st.count) });
  };
  return (
    <div className="flex flex-col gap-4">
      <span className="font-semibold tabular" data-testid="avvio-progress">
        {t("settings.avvio.progress", { done: s.done, total: s.total })}
      </span>
      {now && (
        <section
          aria-labelledby="avvio-adesso"
          className="flex flex-col gap-2 border border-rule p-4"
          data-testid="avvio-adesso"
        >
          <span className="text-[13px] text-muted">{t("settings.avvio.now")}</span>
          <h2 id="avvio-adesso" className="m-0 text-[18px] font-bold">
            {t(text(now.key, "title"))}
          </h2>
          <p className="m-0 max-w-3xl">{now.reason ? status(now) : t(text(now.key, "why"))}</p>
          <div className="flex flex-wrap items-center gap-3">
            {button(now, true)}
            {SKIPPABLE.includes(now.key) && (
              <button
                className="btn btn-quiet"
                disabled={skip.isPending}
                onClick={() => skip.mutate({ step: now.key, on: true })}
              >
                {t("settings.avvio.skip")}
              </button>
            )}
          </div>
        </section>
      )}
      <ErrorNote error={toggle.error ?? skip.error} />
      <ol className="m-0 flex list-none flex-col p-0">
        {s.steps.map((st, i) => (
          <li
            key={st.key}
            className="flex flex-wrap items-start gap-x-3 gap-y-2 border-b border-hair py-3"
            data-testid={`passo-${st.key}`}
            data-done={st.done ? "true" : "false"}
          >
            <span
              aria-hidden="true"
              className={`mt-0.5 inline-flex size-7 shrink-0 items-center justify-center border font-mono text-[12.5px] ${st.skipped ? "border-rule text-muted" : st.done ? "border-ok bg-ok text-bg" : "border-rule text-muted"}`}
            >
              {st.skipped ? "–" : st.done ? "✓" : i + 1}
            </span>
            <div className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
              <span className="font-semibold">
                {t(text(st.key, "title"))}
                <span className="sr-only">
                  {" "}
                  — {t(st.done ? "settings.avvio.stato.fatto" : "settings.avvio.stato.dafare")}
                </span>
              </span>
              <span className="text-[13px] text-muted" data-testid={`passo-${st.key}-stato`}>
                {status(st)}
              </span>
              {issuesOf(st.key).map((is) => (
                <span key={is.code} className="flex flex-wrap items-center gap-x-3 text-[13px]">
                  <span data-testid={`percorso-incoerenza-${is.code}`}>
                    {t(`path.issue.${is.code}` as Key, { count: is.count })}
                  </span>
                  <Link
                    to={ISSUE_LINK[is.code].to as never}
                    search={ISSUE_LINK[is.code].search as never}
                    className="touch-44 inline-flex items-center text-accent underline"
                  >
                    {t(`path.fai.${is.code}` as Key)}
                  </Link>
                </span>
              ))}
            </div>
            {st.skipped ? (
              <button
                className="btn"
                disabled={skip.isPending}
                onClick={() => skip.mutate({ step: st.key, on: false })}
                aria-label={`${t("settings.avvio.resume")}: ${t(text(st.key, "title"))}`}
              >
                {t("settings.avvio.resume")}
              </button>
            ) : (
              st !== now && button(st)
            )}
            {st.key === "trial" && trial && <SetupTrial />}
          </li>
        ))}
      </ol>
      <div className="flex flex-wrap items-center gap-3">
        <Link
          to="/process-map"
          className="touch-44 inline-flex items-center text-accent underline"
          data-testid="avvio-vai-mappa"
        >
          {t("path.mappa")}
        </Link>
        {!now && !s.closed && (
          <button className="btn btn-primary" disabled={toggle.isPending} onClick={() => toggle.mutate(true)}>
            {t("settings.avvio.reclose")}
          </button>
        )}
        {s.closed && (
          <>
            <span className="text-muted" role="status">
              {t("settings.avvio.reclosed")}
            </span>
            <button className="btn" disabled={toggle.isPending} onClick={() => toggle.mutate(false)}>
              {t("settings.avvio.riapri")}
            </button>
          </>
        )}
      </div>
    </div>
  );
}
