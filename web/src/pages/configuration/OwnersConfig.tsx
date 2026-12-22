// Configurazione → Persone → Responsabili (docs/development/config-owners.md): per area e per
// oggetto, chi (un gruppo o una persona) può configurare senza essere amministratore. Solo tenant.admin:
// la pagina Persone si apre già solo a chi amministra. Gruppi e persone si scelgono con il selettore unico.
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CONFIG_AREAS, ownersApi, type ConfigArea, type ConfigKind, type ConfigOwner } from "../../api/ownersApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ConfirmButton, MutError } from "../../components/adminUi";
import { OwnerAddForm } from "./OwnersAddForm";
import { ownerText } from "../../components/OwnersUi";

export function OwnersTab() {
  const t = useT();
  const [area, setArea] = useState<ConfigArea>("processes");
  const all = useQuery({ queryKey: ["config-owners", "all"], queryFn: () => ownersApi.owners() });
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
  const remove = useMutation({ mutationFn: (id: string) => ownersApi.remove(id), onSuccess: refresh });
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
          hint={area === "approvals" ? t("owners.config.whole.approvals") : t("owners.wholeHelp")}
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
      <OwnerAddForm area={area} onAdded={refresh} />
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
                title={t("owners.remove.aria", { name: o.group ?? o.member ?? o.unit ?? "", what: title })}
                onConfirm={() => onRemove(o.id)}
              />
            )}
          </li>
        ))}
      </ul>
    </li>
  );
}
