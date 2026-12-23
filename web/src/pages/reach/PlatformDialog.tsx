// La scheda di una piattaforma: nome, che cos'è, chi la fornisce. Il resto è facoltativo e sta chiuso.
import { useCallback, useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { PLATFORM_KINDS, PROVIDERS, reachApi, type Platform, type PlatformInput } from "../../api/reachApi";
import { usePlatforms, useReload } from "./data";
import { FormActions, Labelled } from "./parts";

const EMPTY: PlatformInput = {
  name: "",
  kind: "vm",
  provider: "",
  location: "",
  patched_by: "",
  team_id: "",
  end_of_support: "",
  note: "",
};
const input = (p: Platform): PlatformInput => ({
  name: p.name,
  kind: p.kind,
  provider: p.provider,
  location: p.location,
  patched_by: p.patched_by,
  team_id: p.team_id,
  end_of_support: p.end_of_support,
  note: p.note,
});

export function PlatformDialog({
  p,
  onSaved,
  onClose,
}: {
  p?: Platform;
  onSaved?: (id: string) => void;
  onClose: () => void;
}) {
  const t = useT();
  const reload = useReload();
  const [v, setV] = useState<PlatformInput>(p ? input(p) : EMPTY);
  const set = (next: Partial<PlatformInput>) => setV((x) => ({ ...x, ...next }));
  const close = useCallback(() => onClose(), [onClose]);
  const save = useMutation({
    mutationFn: () => reachApi.savePlatform(p?.id ?? "", { ...v, name: v.name.trim() }),
    onSuccess: (r) => {
      onSaved?.(r.id);
      reload();
      onClose();
    },
  });
  const archive = useMutation({
    mutationFn: () => reachApi.archivePlatform(p!.id),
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
    <Dialog wide title={p ? t("reach.pf.edit", { name: p.name }) : t("reach.pf.add")} onClose={close}>
      <form className="flex flex-col gap-3" onSubmit={submit}>
        <Labelled label={t("reach.pf.name")}>
          <input
            className="field"
            maxLength={120}
            value={v.name}
            placeholder={t("reach.pf.nameHint")}
            onChange={(e) => set({ name: e.target.value })}
          />
        </Labelled>
        <div className="flex flex-wrap gap-3">
          <Labelled label={t("reach.pf.kind")}>
            <Select
              className="field"
              value={v.kind}
              onChange={(e) => set({ kind: e.target.value as PlatformInput["kind"] })}
            >
              {PLATFORM_KINDS.map((k) => (
                <option key={k} value={k}>
                  {t(`reach.pf.kind.${k}`)}
                </option>
              ))}
            </Select>
          </Labelled>
          <Labelled label={t("reach.pf.provider")}>
            <Select
              className="field"
              value={v.provider}
              onChange={(e) => set({ provider: e.target.value as PlatformInput["provider"] })}
            >
              <option value="">{t("reach.pf.unsaid")}</option>
              {PROVIDERS.map((k) => (
                <option key={k} value={k}>
                  {t(`reach.pf.provider.${k}`)}
                </option>
              ))}
            </Select>
          </Labelled>
        </div>
        <MoreFields v={v} set={set} />
        {p && <SameAs p={p} onDone={onClose} />}
        <ErrorNote error={save.error ?? archive.error} />
        <FormActions busy={save.isPending} ready={!!v.name.trim()} onClose={onClose} />
        {p && p.installations === 0 && (
          <button
            type="button"
            className="btn btn-quiet self-start"
            disabled={archive.isPending}
            onClick={() => archive.mutate()}
          >
            {t("reach.pf.remove")}
          </button>
        )}
      </form>
    </Dialog>
  );
}

/** Due nomi per la stessa piattaforma: succede quando la pipeline usa quello tecnico. */
function SameAs({ p, onDone }: { p: Platform; onDone: () => void }) {
  const t = useT();
  const reload = useReload();
  const others = (usePlatforms().data?.items ?? []).filter((x) => x.id !== p.id);
  const [into, setInto] = useState("");
  const merge = useMutation({
    mutationFn: () => reachApi.mergePlatform(p.id, into),
    onSuccess: () => {
      reload();
      onDone();
    },
  });
  const chosen = others.find((x) => x.id === into);
  if (others.length === 0 && p.aliases.length === 0) return null;
  return (
    <details open={p.from_pipeline && others.length > 0}>
      <summary className="cursor-pointer text-muted">{t("reach.pf.same")}</summary>
      <div className="flex flex-col gap-3 pt-3">
        {p.aliases.length > 0 && (
          <span className="text-[13px] [overflow-wrap:anywhere]">
            {t("reach.pf.aliases", { names: p.aliases.join(", ") })}
          </span>
        )}
        {others.length > 0 && (
          <Labelled label={t("reach.pf.sameAs")} hint={t("reach.pf.sameHint")}>
            <Select className="field" value={into} onChange={(e) => setInto(e.target.value)}>
              <option value="">{t("reach.pf.sameNone")}</option>
              {others.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
            </Select>
          </Labelled>
        )}
        {chosen && (
          <button type="button" className="btn self-start" disabled={merge.isPending} onClick={() => merge.mutate()}>
            {t("reach.pf.merge", { name: chosen.name })}
          </button>
        )}
        <ErrorNote error={merge.error} />
      </div>
    </details>
  );
}

function MoreFields({ v, set }: { v: PlatformInput; set: (x: Partial<PlatformInput>) => void }) {
  const t = useT();
  const teams = useQuery({ queryKey: ["teams"], queryFn: api.teams, staleTime: 60_000 });
  return (
    <details>
      <summary className="cursor-pointer text-muted">{t("reach.pf.more")}</summary>
      <div className="flex flex-wrap gap-3 pt-3">
        <Labelled label={t("reach.pf.location")}>
          <input
            className="field"
            maxLength={200}
            value={v.location}
            placeholder={t("reach.pf.locationHint")}
            onChange={(e) => set({ location: e.target.value })}
          />
        </Labelled>
        <Labelled label={t("reach.pf.patched")}>
          <Select
            className="field"
            value={v.patched_by}
            onChange={(e) => set({ patched_by: e.target.value as PlatformInput["patched_by"] })}
          >
            <option value="">{t("reach.pf.unsaid")}</option>
            <option value="us">{t("reach.pf.patched.us")}</option>
            <option value="provider">{t("reach.pf.patched.provider")}</option>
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
        <Labelled label={t("reach.pf.end")}>
          <input
            type="date"
            className="field"
            value={v.end_of_support}
            onChange={(e) => set({ end_of_support: e.target.value })}
          />
        </Labelled>
        <Labelled label={t("reach.pf.note")}>
          <input className="field" maxLength={2000} value={v.note} onChange={(e) => set({ note: e.target.value })} />
        </Labelled>
      </div>
    </details>
  );
}
