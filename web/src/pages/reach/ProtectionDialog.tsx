// La scheda di una protezione: che cos'è, se blocca o registra soltanto, e che cosa le sta dietro.
import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { PROTECTION_KINDS, reachApi, type Chosen, type Protection, type ProtectionInput } from "../../api/reachApi";
import { usePlatforms, useReload } from "./data";
import { FormActions, Labelled } from "./parts";
import { SingleInstallations } from "./SingleInstallations";

const EVERY = [30, 90, 180, 365];
const EMPTY: ProtectionInput = {
  name: "",
  kind: "waf",
  mode: "block",
  team_id: "",
  note: "",
  verify_days: 180,
  platforms: [],
  installations: [],
};
const input = (p: Protection): ProtectionInput => ({
  name: p.name,
  kind: p.kind,
  mode: p.mode,
  team_id: p.team_id,
  note: p.note,
  verify_days: p.verify_days,
  platforms: p.platforms,
  installations: p.installations,
});

export function ProtectionDialog({ p, onClose }: { p?: Protection; onClose: () => void }) {
  const t = useT();
  const reload = useReload();
  const [v, setV] = useState<ProtectionInput>(p ? input(p) : EMPTY);
  const set = (next: Partial<ProtectionInput>) => setV((x) => ({ ...x, ...next }));
  const save = useMutation({
    mutationFn: () => reachApi.saveProtection(p?.id ?? "", { ...v, name: v.name.trim() }),
    onSuccess: () => {
      reload();
      onClose();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (v.name.trim()) save.mutate();
  };
  return (
    <Dialog wide title={p ? t("reach.pf.edit", { name: p.name }) : t("reach.pr.add")} onClose={onClose}>
      <form className="flex flex-col gap-3" onSubmit={submit}>
        <Labelled label={t("reach.pf.name")}>
          <input
            className="field"
            maxLength={120}
            value={v.name}
            placeholder={t("reach.pr.nameHint")}
            onChange={(e) => set({ name: e.target.value })}
          />
        </Labelled>
        <div className="flex flex-wrap gap-3">
          <Labelled label={t("reach.pf.kind")}>
            <Select
              className="field"
              value={v.kind}
              onChange={(e) => set({ kind: e.target.value as ProtectionInput["kind"] })}
            >
              {PROTECTION_KINDS.map((k) => (
                <option key={k} value={k}>
                  {t(`reach.pr.kind.${k}`)}
                </option>
              ))}
            </Select>
          </Labelled>
          <Labelled label={t("reach.pr.mode")} hint={v.mode === "watch" ? t("reach.pr.modeHint") : undefined}>
            <Select
              className="field"
              value={v.mode}
              onChange={(e) => set({ mode: e.target.value as ProtectionInput["mode"] })}
            >
              <option value="block">{t("reach.pr.mode.block")}</option>
              <option value="watch">{t("reach.pr.mode.watch")}</option>
            </Select>
          </Labelled>
        </div>
        <Behind v={v} set={set} chosen={p?.chosen ?? []} />
        <More v={v} set={set} />
        <ErrorNote error={save.error} />
        <FormActions busy={save.isPending} ready={!!v.name.trim()} onClose={onClose} />
      </form>
    </Dialog>
  );
}

type Fields = { v: ProtectionInput; set: (x: Partial<ProtectionInput>) => void };

function Behind({ v, set, chosen }: Fields & { chosen: Chosen[] }) {
  const t = useT();
  const q = usePlatforms();
  const items = q.data?.items ?? [];
  const toggle = (id: string) =>
    set({ platforms: v.platforms.includes(id) ? v.platforms.filter((x) => x !== id) : [...v.platforms, id] });
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
      <legend className="label mb-1 p-0">{t("reach.pr.protects")}</legend>
      <span className="text-[13px] text-muted">
        {q.data && items.length === 0 ? t("reach.pr.needPlatform") : t("reach.pr.protectsHint")}
      </span>
      {items.map((p) => (
        <label key={p.id} className="flex min-h-[32px] items-center gap-2">
          <input type="checkbox" checked={v.platforms.includes(p.id)} onChange={() => toggle(p.id)} />
          {p.name}
          <span className="text-[12.5px] text-muted">
            {p.applications ? t("reach.pf.apps", { count: p.applications }) : t("reach.pf.noApps")}
          </span>
        </label>
      ))}
      <SingleInstallations ids={v.installations} known={chosen} onChange={(installations) => set({ installations })} />
    </fieldset>
  );
}

function More({ v, set }: Fields) {
  const t = useT();
  const teams = useQuery({ queryKey: ["teams"], queryFn: api.teams, staleTime: 60_000 });
  const every = EVERY.includes(v.verify_days) ? EVERY : [...EVERY, v.verify_days].sort((a, b) => a - b);
  return (
    <details>
      <summary className="cursor-pointer text-muted">{t("reach.pf.more")}</summary>
      <div className="flex flex-wrap gap-3 pt-3">
        <Labelled label={t("reach.pr.every")}>
          <Select
            className="field"
            value={String(v.verify_days)}
            onChange={(e) => set({ verify_days: Number(e.target.value) })}
          >
            {every.map((n) => (
              <option key={n} value={n}>
                {t("reach.pr.days", { count: n })}
              </option>
            ))}
          </Select>
        </Labelled>
        <Labelled label={t("reach.pf.team")}>
          <Select className="field" value={v.team_id} onChange={(e) => set({ team_id: e.target.value })}>
            <option value="">{t("reach.pf.unsaid")}</option>
            {(teams.data?.items ?? []).map((x) => (
              <option key={x.id} value={x.id}>
                {x.name}
              </option>
            ))}
          </Select>
        </Labelled>
        <Labelled label={t("reach.pf.note")}>
          <input className="field" maxLength={2000} value={v.note} onChange={(e) => set({ note: e.target.value })} />
        </Labelled>
      </div>
    </details>
  );
}
