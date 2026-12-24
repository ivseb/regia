// Procedura guidata «Coinvolgi un team»: quale team, quando entra in gioco,
// cosa fa, e un'anteprima in parole semplici prima di scrivere. Scrive da sola il tipo di valutazione,
// la regola del processo e la nuova versione, senza passare da cinque pagine di configurazione.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { EntitySelect, Select } from "../../components/select";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { INVOLVE_PERMS, hasAnyPerm } from "../../configHub/configIndex";
import { useT } from "../../i18n/react";
import { involveApi, type InvolveInput, type InvolveResult } from "../../api/involveTeamApi";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { describeCondition } from "../processEditor/model";

const STEPS = ["team", "quando", "cosa", "conferma"] as const;
type Step = (typeof STEPS)[number];

/** La procedura cambia i processi: a chi non li amministra dice a chi chiedere, invece di rifiutare alla fine. */
export function CoinvolgiPage() {
  const t = useT();
  const me = useMe().data;
  if (hasAnyPerm(me, INVOLVE_PERMS)) return <InvolveSteps perms={me?.active_tenant?.permissions ?? []} />;
  return (
    <>
      <PageHeader path={t("settings.coinvolgi.path")} title={t("settings.coinvolgi.title")} />
      <p className="m-0 max-w-[760px] px-4 pb-12 text-muted md:px-7" data-testid="coinvolgi-chi-puo">
        {t("settings.coinvolgi.whoCan")}
      </p>
    </>
  );
}

function InvolveSteps({ perms }: { perms: string[] }) {
  const t = useT();
  // Un team nuovo lo crea chi può modificare l'architettura (come dalla pagina dei team); gli altri ne scelgono uno.
  const canNewTeam = ["*", "tenant.admin", "architecture.write"].some((p) => perms.includes(p));
  const [step, setStep] = useState<Step>("team");
  const [teamMode, setTeamMode] = useState<"existing" | "new">("existing");
  const [teamId, setTeamId] = useState("");
  const [newTeam, setNewTeam] = useState("");
  const [process, setProcess] = useState("");
  const [phase, setPhase] = useState("");
  const [when, setWhen] = useState("");
  const [review, setReview] = useState(true);
  const [work, setWork] = useState(false);
  const [mandatory, setMandatory] = useState(true);
  const [done, setDone] = useState<InvolveResult | null>(null);

  const processes = useQuery({ queryKey: ["processes"], queryFn: api.processes, staleTime: 30_000 });
  const requestProcesses = (processes.data?.items ?? []).filter(
    (p) => p.type === "business_request" && !p.archived && p.versions.some((v) => v.status === "published"),
  );
  // Con un solo processo non c'è niente da scegliere; con più d'uno decide la persona, non l'ordine dell'elenco.
  const chosen = process || (requestProcesses.length === 1 ? requestProcesses[0].key : "");
  const detail = useQuery({ queryKey: ["process", chosen], queryFn: () => api.process(chosen), enabled: !!chosen });
  const phases = (detail.data?.current?.phases ?? []).filter((p) => !p.off_path);

  const input = (): InvolveInput => ({
    ...(teamMode === "existing" ? { team_id: teamId } : { new_team: newTeam.trim() }),
    process: chosen,
    phase,
    when,
    review,
    work,
    mandatory,
  });
  const preview = useMutation({ mutationFn: () => involveApi.preview(input()) });
  const apply = useMutation({ mutationFn: () => involveApi.apply(input()), onSuccess: setDone });

  const teamOk = teamMode === "existing" ? !!teamId : newTeam.trim().length > 0;
  const idx = STEPS.indexOf(step);
  const goto = (s: Step) => {
    preview.reset();
    apply.reset();
    setStep(s);
    if (s === "conferma") preview.mutate();
  };
  const canNext = step === "team" ? teamOk : step === "quando" ? !!chosen : step === "cosa" ? review || work : false;

  return (
    <>
      <PageHeader path={t("settings.coinvolgi.path")} title={t("settings.coinvolgi.title")} />
      <div className="flex max-w-[760px] flex-col gap-5 px-4 pb-12 md:px-7">
        {done ? (
          <Done r={done} />
        ) : (
          <>
            <p className="m-0 text-muted">{t("settings.coinvolgi.intro")}</p>
            <ol
              aria-label={t("settings.coinvolgi.passi")}
              className="m-0 flex list-none flex-wrap gap-x-5 gap-y-1 p-0 text-[13px]"
            >
              {STEPS.map((s, i) => (
                <li
                  key={s}
                  aria-current={s === step ? "step" : undefined}
                  className={s === step ? "font-semibold text-fg" : "text-muted"}
                >
                  {t("settings.coinvolgi.passo", { n: i + 1, name: t(`settings.coinvolgi.passo.${s}`) })}
                </li>
              ))}
            </ol>

            {step === "team" && (
              <fieldset className="m-0 flex flex-col gap-3 border-0 p-0">
                <legend className="mb-1 text-[17px] font-bold">{t("settings.coinvolgi.team.titolo")}</legend>
                <label className="flex items-center gap-2">
                  <input
                    type="radio"
                    name="team-mode"
                    checked={teamMode === "existing"}
                    onChange={() => setTeamMode("existing")}
                  />
                  {t("settings.coinvolgi.team.existing")}
                </label>
                {teamMode === "existing" && (
                  <EntitySelect
                    kind="team"
                    aria-label={t("settings.coinvolgi.team.choose")}
                    className="field max-w-[420px]"
                    value={teamId}
                    onChange={setTeamId}
                  />
                )}
                {canNewTeam ? (
                  <label className="flex items-center gap-2">
                    <input
                      type="radio"
                      name="team-mode"
                      checked={teamMode === "new"}
                      onChange={() => setTeamMode("new")}
                    />
                    {t("settings.coinvolgi.team.nuovo")}
                  </label>
                ) : (
                  <p className="m-0 text-[12.5px] text-muted" data-testid="coinvolgi-solo-esistenti">
                    {t("settings.coinvolgi.team.onlyExisting")}
                  </p>
                )}
                {canNewTeam && teamMode === "new" && (
                  <input
                    className="field max-w-[420px]"
                    aria-label={t("settings.coinvolgi.team.nome")}
                    placeholder={t("settings.coinvolgi.team.nome")}
                    value={newTeam}
                    maxLength={120}
                    onChange={(e) => setNewTeam(e.target.value)}
                  />
                )}
              </fieldset>
            )}

            {step === "quando" && (
              <div className="flex flex-col gap-3">
                <h2 className="m-0 text-[17px] font-bold">{t("settings.coinvolgi.quando.titolo")}</h2>
                {processes.isPending && <Loading className="m-0 text-muted" />}
                <ErrorNote error={processes.error} />
                {!processes.isPending && requestProcesses.length === 0 && (
                  <p className="m-0 text-muted">{t("settings.coinvolgi.quando.noProcess")}</p>
                )}
                {requestProcesses.length > 0 && (
                  <>
                    <label className="flex max-w-[420px] flex-col gap-1">
                      <span className="label">{t("settings.coinvolgi.quando.processo")}</span>
                      <Select
                        aria-label={t("settings.coinvolgi.quando.processo")}
                        className="field"
                        value={chosen}
                        onChange={(e) => {
                          setProcess(e.target.value);
                          setPhase("");
                        }}
                      >
                        {!chosen && <option value="">{t("settings.coinvolgi.quando.chooseProcess")}</option>}
                        {requestProcesses.map((p) => (
                          <option key={p.key} value={p.key}>
                            {p.name}
                          </option>
                        ))}
                      </Select>
                    </label>
                    <label className="flex max-w-[420px] flex-col gap-1">
                      <span className="label">{t("settings.coinvolgi.quando.fase")}</span>
                      <Select
                        aria-label={t("settings.coinvolgi.quando.fase")}
                        className="field"
                        value={phase}
                        onChange={(e) => setPhase(e.target.value)}
                      >
                        <option value="">{t("settings.coinvolgi.quando.onCreation")}</option>
                        {phases.map((p) => (
                          <option key={p.name} value={p.name}>
                            {t("settings.coinvolgi.quando.entrando", { phase: p.name })}
                          </option>
                        ))}
                      </Select>
                    </label>
                    <div className="flex flex-col gap-1">
                      <span className="label">{t("settings.coinvolgi.quando.condizione")}</span>
                      <p className="m-0 text-[13px] text-muted">{t("settings.coinvolgi.quando.conditionHelp")}</p>
                      <ConditionBuilder
                        value={when}
                        onChange={setWhen}
                        type="business_request"
                        noun={t("settings.coinvolgi.quando.richieste")}
                        label={t("settings.coinvolgi.quando.condizione")}
                      />
                    </div>
                  </>
                )}
              </div>
            )}

            {step === "cosa" && (
              <fieldset className="m-0 flex flex-col gap-3 border-0 p-0">
                <legend className="mb-1 text-[17px] font-bold">{t("settings.coinvolgi.cosa.titolo")}</legend>
                <label className="flex items-start gap-2">
                  <input
                    type="checkbox"
                    className="mt-1"
                    checked={review}
                    onChange={(e) => setReview(e.target.checked)}
                  />
                  <span>
                    <strong>{t("settings.coinvolgi.cosa.parere")}</strong>
                    <span className="block text-[13px] text-muted">{t("settings.coinvolgi.cosa.opinionHelp")}</span>
                  </span>
                </label>
                {review && (
                  <label className="ml-6 flex items-center gap-2">
                    <input type="checkbox" checked={mandatory} onChange={(e) => setMandatory(e.target.checked)} />
                    {t("settings.coinvolgi.cosa.obbligatorio")}
                  </label>
                )}
                <label className="flex items-start gap-2">
                  <input type="checkbox" className="mt-1" checked={work} onChange={(e) => setWork(e.target.checked)} />
                  <span>
                    <strong>{t("settings.coinvolgi.cosa.lavoro")}</strong>
                    <span className="block text-[13px] text-muted">{t("settings.coinvolgi.cosa.workHelp")}</span>
                  </span>
                </label>
              </fieldset>
            )}

            {step === "conferma" && (
              <div className="flex flex-col gap-3">
                <h2 className="m-0 text-[17px] font-bold">{t("settings.coinvolgi.conferma.titolo")}</h2>
                {preview.isPending && <Loading className="m-0 text-muted" />}
                {preview.data && <Summary r={preview.data} />}
                <ErrorNote error={preview.error ?? apply.error} />
              </div>
            )}

            <div className="flex flex-wrap gap-2 pt-1">
              {idx > 0 && (
                <button type="button" className="btn min-h-11 md:min-h-0" onClick={() => goto(STEPS[idx - 1])}>
                  {t("settings.coinvolgi.indietro")}
                </button>
              )}
              {step !== "conferma" && (
                <button
                  type="button"
                  className="btn btn-primary min-h-11 md:min-h-0"
                  disabled={!canNext}
                  onClick={() => goto(STEPS[idx + 1])}
                >
                  {t("settings.coinvolgi.avanti")}
                </button>
              )}
              {step === "conferma" && (
                <button
                  type="button"
                  className="btn btn-primary min-h-11 md:min-h-0"
                  disabled={!preview.data || apply.isPending}
                  onClick={() => apply.mutate()}
                >
                  {t("settings.coinvolgi.conferma.scrivi")}
                </button>
              )}
            </div>
          </>
        )}
      </div>
    </>
  );
}

/** L'anteprima in parole semplici: una riga per ogni cosa che verrà scritta. */
function Summary({ r }: { r: InvolveResult }) {
  const t = useT();
  const when = r.rule.when ? describeCondition(r.rule.when) : "";
  const event = r.rule.phase
    ? t("settings.coinvolgi.sintesi.entrando", { phase: r.rule.phase })
    : t("settings.coinvolgi.sintesi.onCreation");
  const does = [
    r.review && t("settings.coinvolgi.sintesi.opensOpinion"),
    r.work && t("settings.coinvolgi.sintesi.createImpact", { team: r.team }),
  ]
    .filter(Boolean)
    .join(t("settings.coinvolgi.sintesi.e"));
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0">
        {t(r.applied ? "settings.coinvolgi.sintesi.introFact" : "settings.coinvolgi.sintesi.intro")}
      </p>
      <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5">
        {r.team_new && <li>{t("settings.coinvolgi.sintesi.newTeam", { team: r.team })}</li>}
        {r.review && (
          <li>
            {t(
              r.review.mandatory
                ? "settings.coinvolgi.sintesi.typeRequired"
                : "settings.coinvolgi.sintesi.typeOptional",
              { name: r.review.type_name },
            )}
          </li>
        )}
        {r.review && <li>{t("settings.coinvolgi.sintesi.questionario")}</li>}
        <li>
          {t(when ? "settings.coinvolgi.sintesi.ruleCondition" : "settings.coinvolgi.sintesi.regola", {
            process: r.rule.process_name,
            event,
            condition: when,
            does,
          })}
        </li>
        <li>{t("settings.coinvolgi.sintesi.versione", { n: r.version, process: r.rule.process_name })}</li>
      </ul>
      {r.warnings.includes("team_empty") && (
        <p className="m-0 text-[13px] text-muted">{t("settings.coinvolgi.sintesi.emptyTeam", { team: r.team })}</p>
      )}
      <p className="m-0 text-[13px] text-muted">{t("settings.coinvolgi.sintesi.started_f_pl")}</p>
    </div>
  );
}

function Done({ r }: { r: InvolveResult }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3" role="status">
      <h2 className="m-0 text-[17px] font-bold">{t("settings.coinvolgi.fatto.titolo", { team: r.team })}</h2>
      <Summary r={r} />
      <div className="flex flex-wrap gap-x-5 gap-y-2">
        <Link
          to="/processes/$key"
          params={{ key: r.rule.process }}
          search={{ rule: r.rule.key }}
          className="text-accent underline"
        >
          {t("settings.coinvolgi.fatto.seeRule")}
        </Link>
        {r.review && (
          <Link
            to="/settings/assessments"
            search={{ tab: "models", model: r.review.template_key }}
            className="text-accent underline"
          >
            {t("settings.coinvolgi.fatto.editQuestionnaire")}
          </Link>
        )}
        <Link to="/settings/involve" className="text-accent underline" reloadDocument>
          {t("settings.coinvolgi.fatto.altro")}
        </Link>
      </div>
    </div>
  );
}
