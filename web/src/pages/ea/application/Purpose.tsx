// «A che cosa serve e dove va»: gli asset logici di cui fa parte, le funzioni aziendali che sostiene e la decisione sul
// suo futuro. I legami si aggiungono e si tolgono uno alla volta, senza un «Salva» finale.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type ElementDetail } from "../../../api";
import { TIME, eaApi, type Profile, type TimeRating } from "../../../api/eaApi";
import { OptionSelect, Select } from "../../../components/select";
import { ErrorNote } from "../../../components/ui";
import { useT } from "../../../i18n/react";
import { FactForm, type Fact } from "./factParts";

type App = NonNullable<ElementDetail["application"]>;
type Item = { id: string; key: string; name: string };

export function usePurpose(app: App, profile: Profile | undefined, full: boolean): Fact[] {
  const t = useT();
  const assets = useQuery({ queryKey: ["assets"], queryFn: api.assets, staleTime: 30_000 });
  const mine = (assets.data?.items ?? []).filter((a) => a.components.some((c) => c.application_id === app.id));
  const facts: Fact[] = [
    {
      id: "assets",
      label: t("work.elementsections.logicalAssets"),
      value: mine.length > 0 ? <Names items={mine} /> : null,
      editor: full
        ? (close) => (
            <LinksForm
              label={t("work.elementsections.logicalAssets")}
              linked={mine}
              all={assets.data?.items ?? []}
              empty={t("ea.application.noAssets")}
              add={(id) => api.addComponent(id, app.id, "composed_of")}
              remove={(id) => api.removeComponent(id, app.id)}
              onClose={close}
            />
          )
        : undefined,
    },
  ];
  if (!profile) return facts;
  const rating = profile.node.time as TimeRating | undefined;
  return [
    ...facts,
    {
      id: "capabilities",
      label: t("ea.application.capabilities"),
      value: profile.capabilities.length > 0 ? <Names items={profile.capabilities} /> : null,
      editor: full ? (close) => <CapabilitiesForm profile={profile} onClose={close} /> : undefined,
    },
    {
      id: "time",
      label: t("ea.landscape.tone.time"),
      value: rating ? (
        <>
          <span className="font-semibold">{TIME[rating]}</span>
          {profile.time_note && <span className="block text-muted">{profile.time_note}</span>}
        </>
      ) : null,
      editor: full ? (close) => <FutureForm profile={profile} onClose={close} /> : undefined,
    },
  ];
}

function Names({ items }: { items: Item[] }): ReactNode {
  return items.map((x, i) => (
    <span key={x.id}>
      {i > 0 && ", "}
      <Link to="/e/$key" params={{ key: x.key }}>
        {x.name}
      </Link>
    </span>
  ));
}

function CapabilitiesForm({ profile, onClose }: { profile: Profile; onClose: () => void }) {
  const t = useT();
  const all = useQuery({ queryKey: ["ea", "capabilities"], queryFn: eaApi.capabilities });
  const n = profile.node.id;
  return (
    <LinksForm
      label={t("ea.application.capabilities")}
      linked={profile.capabilities}
      all={all.data?.items ?? []}
      empty={t("ea.application.noCapabilities")}
      add={(id) => eaApi.linkCapability(id, n)}
      remove={(id) => eaApi.unlinkCapability(id, n)}
      onClose={onClose}
    />
  );
}

function LinksForm({
  label,
  linked,
  all,
  empty,
  add,
  remove,
  onClose,
}: {
  label: string;
  linked: Item[];
  all: Item[];
  /** Che cosa dire se non c'è nulla da scegliere. */
  empty: string;
  add: (id: string) => Promise<unknown>;
  remove: (id: string) => Promise<unknown>;
  onClose: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [pick, setPick] = useState("");
  const onSuccess = () => {
    setPick("");
    for (const key of ["assets", "applications", "ea", "element", "continuity"])
      qc.invalidateQueries({ queryKey: [key] });
  };
  const link = useMutation({ mutationFn: add, onSuccess });
  const unlink = useMutation({ mutationFn: remove, onSuccess });
  const free = all.filter((x) => !linked.some((l) => l.id === x.id));
  const busy = link.isPending || unlink.isPending;
  return (
    <div role="group" aria-label={t("ea.application.editOf", { what: label })} className="flex min-w-0 flex-col gap-2">
      {linked.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0">
          {linked.map((x) => (
            <li key={x.id} className="flex items-baseline gap-3 py-1">
              <span className="min-w-0 flex-1 break-words">{x.name}</span>
              <button
                type="button"
                className="text-[12px] text-muted underline hover:text-danger"
                aria-label={t("ea.application.unlink", { name: x.name })}
                disabled={busy}
                onClick={() => unlink.mutate(x.id)}
              >
                {t("ea.application.remove")}
              </button>
            </li>
          ))}
        </ul>
      )}
      {free.length > 0 ? (
        <OptionSelect
          className="field max-w-xs"
          aria-label={t("ea.application.linkTo", { what: label })}
          placeholder={t("ea.application.choose")}
          options={free.map((x) => ({ value: x.id, label: x.name }))}
          value={pick}
          disabled={busy}
          onChange={(id: string) => {
            setPick(id);
            if (id) link.mutate(id);
          }}
        />
      ) : (
        all.length === 0 && <p className="m-0 text-muted">{empty}</p>
      )}
      <button type="button" className="btn self-start" onClick={onClose}>
        {t("governance.compliance.close")}
      </button>
      <ErrorNote error={link.error ?? unlink.error} />
    </div>
  );
}

function FutureForm({ profile, onClose }: { profile: Profile; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const label = t("ea.landscape.tone.time");
  return (
    <FactForm
      label={label}
      initial={{ rating: profile.node.time ?? "", note: profile.time_note }}
      onSave={async (v) => {
        await eaApi.setTime(profile.node.id, v.rating, v.note.trim());
        void qc.invalidateQueries({ queryKey: ["ea"] });
        void qc.invalidateQueries({ queryKey: ["activity"] });
      }}
      onClose={onClose}
    >
      {(v, set) => (
        <>
          <Select
            className="field max-w-xs"
            aria-label={label}
            value={v.rating}
            onChange={(e) => set({ ...v, rating: e.target.value })}
          >
            <option value="">{t("ea.application.undecided")}</option>
            {Object.entries(TIME).map(([k, name]) => (
              <option key={k} value={k}>
                {name}
              </option>
            ))}
          </Select>
          <label className="flex flex-col gap-1">
            <span className="label">{t("ea.application.why")}</span>
            <input className="field" value={v.note} onChange={(e) => set({ ...v, note: e.target.value })} />
          </label>
        </>
      )}
    </FactForm>
  );
}
