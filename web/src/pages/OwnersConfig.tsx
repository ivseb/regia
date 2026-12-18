// Configurazione → Persone → Responsabili (docs/sviluppo/responsabili-configurazione.md): per area e per
// oggetto, chi (un gruppo o una persona) può configurare senza essere amministratore. Solo tenant.admin:
// la pagina Persone si apre già solo a chi amministra. Gruppi e persone si scelgono con il selettore unico.
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AREA_KINDS,
  CONFIG_AREAS,
  responsabiliApi,
  type ConfigArea,
  type ConfigKind,
  type ConfigOwner,
} from "../ownersApi";
import { EntitySelect, OptionSelect } from "../select";
import { ErrorNote, Loading, useInvioUnico } from "../ui";
import { useT } from "../i18n/react";
import { ConfirmButton, MutError } from "./adminUi";
import { ownerText } from "./OwnersUi";

type Scope = "whole" | "object";
type Who = "group" | "member";

export function ResponsabiliTab() {
  const t = useT();
  const [area, setArea] = useState<ConfigArea>("processes");
  const all = useQuery({ queryKey: ["config-owners", "all"], queryFn: () => responsabiliApi.owners() });
  const counts = useMemo(() => {
    const c: Record<string, number> = {};
    for (const o of all.data?.items ?? []) if (!o.implicit) c[o.area] = (c[o.area] ?? 0) + 1;
    return c;
  }, [all.data]);
  return (
    <div className="flex flex-col gap-5 px-4 pb-12 pt-5 md:px-7" data-testid="responsabili-pagina">
      <div className="flex max-w-3xl flex-col gap-2">
        <h2 className="m-0 text-[18px] font-bold">{t("owners.title")}</h2>
        <p className="m-0 text-muted">{t("owners.intro")}</p>
        <p className="m-0 text-muted">{t("owners.intro2")}</p>
      </div>
      <div role="group" aria-label={t("owners.title")} className="flex flex-wrap gap-2">
        {CONFIG_AREAS.map((a) => (
          <button
            key={a}
            type="button"
            className={`btn touch-44 ${area === a ? "btn-primary" : ""}`}
            aria-pressed={area === a}
            onClick={() => setArea(a)}
            data-testid={`responsabili-area-${a}`}
          >
            {t(`owners.area.${a}` as const)}
            {counts[a] ? <span className="ml-2 font-mono text-[11.5px] tabular">{counts[a]}</span> : null}
          </button>
        ))}
      </div>
      {all.isPending && <Loading className="text-muted" />}
      {all.error && <ErrorNote error={all.error} />}
      {all.data && <AreaPanel key={area} area={area} owners={all.data.items.filter((o) => o.area === area)} />}
    </div>
  );
}

function AreaPanel({ area, owners }: { area: ConfigArea; owners: ConfigOwner[] }) {
  const t = useT();
  const qc = useQueryClient();
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["config-owners"] });
    void qc.invalidateQueries({ queryKey: ["me"] });
  };
  const remove = useMutation({ mutationFn: (id: string) => responsabiliApi.remove(id), onSuccess: refresh });
  const whole = owners.filter((o) => o.kind === "");
  const byObject = new Map<string, ConfigOwner[]>();
  for (const o of owners.filter((x) => x.kind !== "")) {
    const k = `${o.kind}|${o.key}`;
    byObject.set(k, [...(byObject.get(k) ?? []), o]);
  }
  return (
    <section
      className="flex max-w-3xl flex-col gap-4"
      aria-labelledby={`resp-${area}`}
      data-testid={`responsabili-${area}`}
    >
      <div className="flex flex-col gap-1 border-b-2 border-rule pb-1.5">
        <h3 id={`resp-${area}`} className="m-0 text-[16px] font-bold">
          {t(`owners.area.${area}` as const)}
        </h3>
        <span className="text-[12.5px] text-muted">{t(`owners.area.${area}.d` as const)}</span>
      </div>
      <ul className="m-0 flex list-none flex-col p-0" data-testid="responsabili-elenco">
        <OwnerGroup
          title={t("owners.whole")}
          hint={area === "approvals" ? t("owners.config.tutta.approvals") : t("owners.wholeHelp")}
          owners={whole}
          onRemove={(id) => remove.mutate(id)}
          pending={remove.isPending}
        />
        {[...byObject.values()].map((list) => (
          <OwnerGroup
            key={`${list[0].kind}|${list[0].key}`}
            title={list[0].object_name || list[0].key}
            kind={list[0].kind as ConfigKind}
            owners={list}
            onRemove={(id) => remove.mutate(id)}
            pending={remove.isPending}
          />
        ))}
      </ul>
      {owners.length === 0 && (
        <p className="m-0 text-muted" role="status">
          {t("owners.empty")}
        </p>
      )}
      <MutError errors={[remove.error]} />
      <AddForm area={area} onAdded={refresh} />
    </section>
  );
}

function OwnerGroup({
  title,
  hint,
  kind,
  owners,
  onRemove,
  pending,
}: {
  title: string;
  hint?: string;
  kind?: ConfigKind;
  owners: ConfigOwner[];
  onRemove: (id: string) => void;
  pending: boolean;
}) {
  const t = useT();
  if (owners.length === 0 && !kind) return null;
  return (
    <li className="flex flex-col gap-1 border-b border-hair py-2.5" data-testid="responsabili-oggetto">
      <div className="flex flex-wrap items-baseline gap-x-2">
        <span className="font-semibold">{title}</span>
        {kind && (
          <span className="border border-rule px-1.5 text-[11.5px] font-semibold text-muted">
            {t(`owners.kind.${kind}` as const)}
          </span>
        )}
      </div>
      {hint && <span className="text-[12.5px] text-muted">{hint}</span>}
      <ul className="m-0 flex list-none flex-col p-0">
        {owners.map((o) => (
          <li
            key={o.id || `${o.kind}|${o.key}|${o.member_id}`}
            className="flex flex-wrap items-center gap-x-3 gap-y-1 py-1"
            data-testid="responsabili-persona"
          >
            <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
              {ownerText(t, o)}
              {o.implicit && <span className="ml-2 text-[12px] text-muted">{t("owners.implicit")}</span>}
            </span>
            {!o.implicit && (
              <ConfirmButton
                label={t("owners.remove")}
                confirm={t("owners.removeConfirm")}
                danger
                pending={pending}
                title={t("owners.remove.aria", { name: o.group ?? o.member ?? "", what: title })}
                onConfirm={() => onRemove(o.id)}
              />
            )}
          </li>
        ))}
      </ul>
    </li>
  );
}

/**
 * Cosa dà «Tutta l'area» prima di assegnarla: in «Chi
 * approva» vuol dire tutti gli iter, dalle richieste ai gate. Si elencano gli oggetti che oggi
 * copre e si suggerisce «Un solo oggetto» quando ne basta uno.
 */
function WholeAreaNote({ area, names }: { area: ConfigArea; names: string[] }) {
  const t = useT();
  const shown = names.slice(0, 12);
  const list = shown.join(", ") + (names.length > shown.length ? ", …" : "");
  return (
    <p
      role="note"
      className="m-0 flex flex-col gap-0.5 border-l-2 border-flag pl-3 text-[12.5px]"
      data-testid="responsabili-tutta-area"
    >
      <span className="font-semibold">
        {area === "approvals" ? t("owners.config.tutta.approvals") : t("owners.config.tutta.generico")}
      </span>
      {names.length > 0 && <span className="text-muted">{t("owners.config.tutta.oggi", { list })}</span>}
      <span>{t("owners.config.tutta.suggerimento")}</span>
    </p>
  );
}

function AddForm({ area, onAdded }: { area: ConfigArea; onAdded: () => void }) {
  const t = useT();
  const kinds = AREA_KINDS[area];
  const [scope, setScope] = useState<Scope>("whole");
  const [kind, setKind] = useState<ConfigKind | "">(kinds[0] ?? "");
  const [obj, setObj] = useState("");
  const [who, setWho] = useState<Who>("group");
  const [target, setTarget] = useState("");
  const objects = useQuery({
    queryKey: ["config-owners", "objects", area],
    queryFn: () => responsabiliApi.objects(area),
    enabled: kinds.length > 0,
  });
  const options = useMemo(
    () =>
      (objects.data?.items ?? []).filter((o) => o.kind === kind).map((o) => ({ value: o.key, label: o.name || o.key })),
    [objects.data, kind],
  );
  const add = useInvioUnico({
    mutationFn: () =>
      responsabiliApi.add({
        area,
        kind: scope === "whole" ? "" : kind,
        key: scope === "whole" ? "" : obj,
        ...(who === "group" ? { group_id: target } : { member_id: target }),
      }),
    onSuccess: () => {
      setTarget("");
      setObj("");
      onAdded();
    },
  });
  const ready = target !== "" && (scope === "whole" || obj !== "");
  return (
    <form
      className="flex flex-col gap-3 border border-hair p-3"
      aria-label={t("owners.add.title")}
      data-testid="responsabili-aggiungi"
      onSubmit={(e) => {
        e.preventDefault();
        if (ready) add.mutate();
      }}
    >
      <h4 className="m-0 text-[14px] font-bold">{t("owners.add.title")}</h4>
      {kinds.length > 0 && (
        <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
          <legend className="label p-0">{t("owners.add.what")}</legend>
          <div className="flex flex-wrap gap-x-5 gap-y-1">
            {(["whole", "object"] as const).map((s) => (
              <label key={s} className="flex min-h-11 items-center gap-2 md:min-h-0">
                <input type="radio" name={`resp-scope-${area}`} checked={scope === s} onChange={() => setScope(s)} />
                {s === "whole" ? t("owners.add.whatWhole") : t("owners.add.whatObject")}
              </label>
            ))}
          </div>
        </fieldset>
      )}
      {scope === "whole" && kinds.length > 0 && (
        <WholeAreaNote area={area} names={(objects.data?.items ?? []).map((o) => o.name || o.key)} />
      )}
      {scope === "object" && kinds.length > 0 && (
        <div className="flex flex-col gap-2 md:flex-row">
          {kinds.length > 1 && (
            <label className="flex flex-col gap-1 md:w-56">
              <span className="label">{t("owners.add.kind")}</span>
              <OptionSelect
                aria-label={t("owners.add.kind")}
                value={kind}
                onChange={(v) => {
                  setKind(v as ConfigKind);
                  setObj("");
                }}
                options={kinds.map((k) => ({ value: k, label: t(`owners.kind.${k}` as const) }))}
              />
            </label>
          )}
          <label className="flex min-w-0 flex-1 flex-col gap-1">
            <span className="label">{t("owners.add.object")}</span>
            <OptionSelect
              aria-label={t("owners.add.object")}
              value={obj}
              onChange={setObj}
              options={options}
              placeholder={t("owners.add.objectPlaceholder")}
            />
            {objects.data && options.length === 0 && (
              <span className="text-[12.5px] text-muted">{t("owners.add.noObjects")}</span>
            )}
          </label>
        </div>
      )}
      <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
        <legend className="label p-0">{t("owners.add.who")}</legend>
        <div className="flex flex-wrap gap-x-5 gap-y-1">
          {(["group", "member"] as const).map((w) => (
            <label key={w} className="flex min-h-11 items-center gap-2 md:min-h-0">
              <input
                type="radio"
                name={`resp-who-${area}`}
                checked={who === w}
                onChange={() => {
                  setWho(w);
                  setTarget("");
                }}
              />
              {w === "group" ? t("owners.add.whoGroup") : t("owners.add.whoPerson")}
            </label>
          ))}
        </div>
        <EntitySelect
          key={who}
          kind={who}
          className="field min-w-0 md:max-w-md"
          aria-label={t(who === "member" ? "owners.add.member" : "owners.add.group")}
          memory={`owners.${who}`}
          value={target}
          onChange={setTarget}
        />
      </fieldset>
      <MutError errors={[add.error]} />
      <div>
        <button className="btn btn-primary touch-44" disabled={!ready || add.isPending}>
          {t("owners.add.submit")}
        </button>
      </div>
    </form>
  );
}
