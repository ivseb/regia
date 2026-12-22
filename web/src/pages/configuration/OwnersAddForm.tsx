// Il modulo «Aggiungi un responsabile»: tutta l'area o un oggetto, a un gruppo, a una persona o a un'unità.
// Lo usano l'elenco dei responsabili della guida di avvio e il riquadro «Lo gestisce» delle schede d'oggetto.
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AREA_KINDS, ownersApi, type ConfigArea, type ConfigKind } from "../../api/ownersApi";
import { EntitySelect, OptionSelect } from "../../components/select";
import { useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { MutError } from "../../components/adminUi";

type Scope = "whole" | "object";
type Who = "group" | "member" | "unit";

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
        {area === "approvals" ? t("owners.config.whole.approvals") : t("owners.config.whole.generic")}
      </span>
      {names.length > 0 && <span className="text-muted">{t("owners.config.whole.oggi", { list })}</span>}
      <span>{t("owners.config.whole.suggestion")}</span>
    </p>
  );
}

export function OwnerAddForm({
  area,
  fixed,
  onAdded,
}: {
  area: ConfigArea;
  /** Un oggetto già scelto (la scheda da cui si arriva): non si chiede per cosa. */
  fixed?: { kind: ConfigKind; key: string };
  onAdded: () => void;
}) {
  const t = useT();
  const kinds = AREA_KINDS[area];
  const [scope, setScope] = useState<Scope>(fixed ? "object" : "whole");
  const [kind, setKind] = useState<ConfigKind | "">(fixed?.kind ?? kinds[0] ?? "");
  const [obj, setObj] = useState(fixed?.key ?? "");
  const [who, setWho] = useState<Who>("group");
  const [target, setTarget] = useState("");
  const objects = useQuery({
    queryKey: ["config-owners", "objects", area],
    queryFn: () => ownersApi.objects(area),
    enabled: kinds.length > 0 && !fixed,
  });
  const options = useMemo(
    () =>
      (objects.data?.items ?? []).filter((o) => o.kind === kind).map((o) => ({ value: o.key, label: o.name || o.key })),
    [objects.data, kind],
  );
  const add = useSingleSubmission({
    mutationFn: () =>
      ownersApi.add({
        area,
        kind: scope === "whole" ? "" : kind,
        key: scope === "whole" ? "" : obj,
        ...(who === "group"
          ? { group_id: target }
          : who === "unit"
            ? { holder_unit_id: target }
            : { member_id: target }),
      }),
    onSuccess: () => {
      setTarget("");
      if (!fixed) setObj("");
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
      {kinds.length > 0 && !fixed && (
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
      {scope === "whole" && kinds.length > 0 && !fixed && (
        <WholeAreaNote area={area} names={(objects.data?.items ?? []).map((o) => o.name || o.key)} />
      )}
      {scope === "object" && kinds.length > 0 && !fixed && (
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
          {(["group", "member", "unit"] as const).map((w) => (
            <label key={w} className="flex min-h-11 items-center gap-2 md:min-h-0">
              <input
                type="radio"
                name={`resp-who-${area}-${fixed?.key ?? ""}`}
                checked={who === w}
                onChange={() => {
                  setWho(w);
                  setTarget("");
                }}
              />
              {w === "group"
                ? t("owners.add.whoGroup")
                : w === "unit"
                  ? t("owners.add.whoUnit")
                  : t("owners.add.whoPerson")}
            </label>
          ))}
        </div>
        <EntitySelect
          key={who}
          kind={who}
          className="field min-w-0 md:max-w-md"
          aria-label={t(
            who === "member" ? "owners.add.member" : who === "unit" ? "owners.add.unit" : "owners.add.group",
          )}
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
