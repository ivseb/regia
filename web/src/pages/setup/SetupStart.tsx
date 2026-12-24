// La prima domanda di «Inizia da qui»: come volete lavorare. Chi configura sceglie in parole sue; quali modelli servono e
// in che ordine lo decide il server (internal/api/setup/setup_start.go).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { setupApi, type SetupPreview, type StartChoice, type StartInput } from "../../api/setupApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { CopyFields } from "./SetupCopy";
import { PreviewList } from "./SetupPreview";

const CHOICES = ["regulated", "standard", "team"] as const satisfies readonly StartChoice[];
/** Una scelta di partenza, oppure la copia da un'altra organizzazione. */
type Asked = StartInput | { copy: string };

export function SetupStart({
  fresh,
  result,
  onApplied,
}: {
  fresh: boolean;
  result: SetupPreview | null;
  onApplied: (v: SetupPreview) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe().data;
  const org = me?.tenants.find((o) => o.tenant_id === me.active_tenant?.tenant_id)?.name ?? "";
  const [choice, setChoice] = useState<(typeof CHOICES)[number] | "copy">("regulated");
  const [finance, setFinance] = useState(false);
  const [persona, setPersona] = useState({ board_key: "HL", team_name: t("settings.persona.defaultTeam") });
  // La scelta di cui si guarda l'anteprima: cambiando le risposte si torna alla domanda.
  const [asked, setAsked] = useState<Asked | null>(null);
  const [source, setSource] = useState("");
  const sources = useQuery({ queryKey: ["avvio", "copia"], queryFn: setupApi.copySources }).data?.items ?? [];
  const from = source || (sources[0]?.tenant_id ?? "");
  const copying = !!asked && "copy" in asked;
  const copied = sources.find((o) => o.tenant_id === from)?.name ?? "";
  const input: Asked =
    choice === "copy"
      ? { copy: from }
      : choice === "team"
        ? { choice, board_key: persona.board_key.trim().toUpperCase(), team_name: persona.team_name.trim() }
        : { choice, finance };
  const preview = useQuery({
    queryKey: ["avvio", "partenza", asked],
    queryFn: () => (copying ? setupApi.copyPreview(asked.copy) : setupApi.startPreview(asked as StartInput)),
    enabled: !!asked && !result,
    retry: false,
  });
  const apply = useMutation({
    mutationFn: (v: Asked) => ("copy" in v ? setupApi.copyApply(v.copy) : setupApi.startApply(v)),
    onSuccess: (data, v) => {
      if ("copy" in v || v.choice !== "empty") onApplied(data);
      // La copia cambia tipi, campi e processi: ciò che si era già letto non vale più.
      if ("copy" in v) return qc.invalidateQueries();
      for (const k of ["avvio", "me", "tenant-modules"]) qc.invalidateQueries({ queryKey: [k] });
    },
  });
  if (result) return <Applied result={result} />;
  if (asked)
    return (
      <section className="flex flex-col gap-4" data-testid="avvio-anteprima">
        <h2 className="m-0 text-[20px] font-bold">
          {copying ? t("settings.story.copyTitle", { org: copied }) : t("settings.story.title")}
        </h2>
        <p className="m-0 max-w-3xl text-muted">
          {copying ? t("settings.avvio.copy.previewText", { org: copied }) : <Answers v={asked as StartInput} />}
        </p>
        {preview.isPending && <Loading />}
        <ErrorNote error={preview.error ?? apply.error} />
        {preview.data && <PreviewList data={preview.data} />}
        {!copying && <p className="m-0 max-w-3xl text-[13px] text-muted">{t("settings.avvio.start.previewText")}</p>}
        <div className="flex flex-wrap gap-3">
          <button
            className="btn btn-primary"
            disabled={!preview.data || apply.isPending}
            onClick={() => apply.mutate(asked)}
            data-testid="avvio-applica"
          >
            {t(apply.isPending ? "settings.avvio.applicazione" : "settings.avvio.start.apply")}
          </button>
          <button className="btn" disabled={apply.isPending} onClick={() => setAsked(null)}>
            {t("settings.avvio.start.back")}
          </button>
        </div>
      </section>
    );
  return (
    <form
      className="flex flex-col gap-4"
      data-testid="avvio-scelta"
      onSubmit={(e) => {
        e.preventDefault();
        setAsked(input);
      }}
    >
      <h2 className="m-0 text-[20px] font-bold" id="avvio-domanda">
        {t("settings.avvio.start.question", { org })}
      </h2>
      <p className="m-0 max-w-3xl text-muted">{t("settings.avvio.start.hint")}</p>
      <div role="radiogroup" aria-labelledby="avvio-domanda" className="flex flex-col">
        {[...CHOICES, ...(sources.length > 0 ? (["copy"] as const) : [])].map((k) => (
          <label key={k} className="flex cursor-pointer items-start gap-3 border-b border-hair py-3">
            <input
              type="radio"
              name="start"
              className="mt-1"
              checked={choice === k}
              onChange={() => setChoice(k)}
              data-testid={`avvio-scelta-${k}`}
            />
            <span className="min-w-0">
              <span className="font-semibold">{t(`settings.avvio.start.${k}.title`)}</span>
              <span className="block text-[13px] text-muted">{t(`settings.avvio.start.${k}.text`)}</span>
            </span>
          </label>
        ))}
      </div>
      {choice === "team" && <PersonaFields value={persona} onChange={setPersona} />}
      {choice === "copy" && <CopyFields sources={sources} value={from} onChange={setSource} />}
      {(choice === "regulated" || choice === "standard") && (
        <label className="flex min-h-11 cursor-pointer items-start gap-3">
          <input
            type="checkbox"
            className="mt-1"
            checked={finance}
            onChange={(e) => setFinance(e.target.checked)}
            data-testid="avvio-finanza"
          />
          <span>
            {t("settings.avvio.start.finance")}
            <span className="block text-[13px] text-muted">{t("settings.avvio.start.financeText")}</span>
          </span>
        </label>
      )}
      <ErrorNote error={apply.error} />
      <div className="flex flex-wrap items-center gap-3">
        <button type="submit" className="btn btn-primary">
          {t("settings.avvio.start.preview")}
        </button>
        {fresh ? (
          <button
            type="button"
            className="btn"
            disabled={apply.isPending}
            onClick={() => apply.mutate({ choice: "empty" })}
            data-testid="avvio-vuoto"
          >
            {t("settings.avvio.start.empty")}
          </button>
        ) : (
          <Link to="/settings/setup" className="btn no-underline">
            {t("settings.common.annulla")}
          </Link>
        )}
      </div>
    </form>
  );
}

/** Le risposte date, per ricordare da che cosa nasce ciò che si legge sotto. */
function Answers({ v }: { v: StartInput }) {
  const t = useT();
  if (v.choice === "empty") return null;
  const given = [t(`settings.avvio.start.${v.choice}.title`), v.finance ? t("settings.story.finance") : ""];
  return `${given.filter(Boolean).join(" · ")}. ${t("settings.story.later")}`;
}

function Applied({ result }: { result: SetupPreview }) {
  const t = useT();
  const board = result.items.find((i) => i.kind === "board");
  return (
    <section className="flex flex-col gap-4" data-testid="avvio-applicato">
      <h2 className="m-0 text-[20px] font-bold">{t("settings.story.title")}</h2>
      <div className="flex flex-wrap gap-3">
        <Link to="/settings/setup" search={{ tab: "list" }} className="btn btn-primary no-underline">
          {t("settings.avvio.start.next")}
        </Link>
        {board && (
          <Link
            to={"/delivery/board" as never}
            search={{ space: board.key } as never}
            className="btn no-underline"
            data-testid="modello-apri-board"
          >
            {t("settings.persona.doneGoBoard")}
          </Link>
        )}
      </div>
      <PreviewList data={result} done />
    </section>
  );
}

type PersonaDraft = { board_key: string; team_name: string };

function PersonaFields({ value, onChange }: { value: PersonaDraft; onChange: (v: PersonaDraft) => void }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3" data-testid="persona-campi">
      <div className="flex flex-wrap gap-3">
        <label className="flex w-40 flex-col gap-1">
          <span className="label">{t("settings.persona.chiave")}</span>
          <input
            className="field font-mono uppercase"
            value={value.board_key}
            maxLength={20}
            onChange={(e) => onChange({ ...value, board_key: e.target.value.toUpperCase() })}
            aria-describedby="persona-chiave-aiuto"
          />
        </label>
        <label className="flex min-w-48 flex-1 flex-col gap-1">
          <span className="label">{t("settings.persona.team")}</span>
          <input
            className="field"
            value={value.team_name}
            maxLength={120}
            onChange={(e) => onChange({ ...value, team_name: e.target.value })}
          />
        </label>
      </div>
      <p id="persona-chiave-aiuto" className="m-0 text-[12.5px] text-muted">
        {t("settings.persona.keyHelp")} {t("settings.persona.teamHelp")}
      </p>
      <p className="m-0 text-[12.5px] text-muted">{t("settings.persona.nota")}</p>
    </div>
  );
}
