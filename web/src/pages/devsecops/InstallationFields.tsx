// Dove risponde un'installazione: gli indirizzi, ognuno con chi lo raggiunge, e la piattaforma su cui gira. Un sito può
// essere di tutti e la sua console no: per questo ogni indirizzo ha la sua esposizione.
import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import type {
  ExposureBlock,
  Installation,
  InstallationAddress,
  InstallationInput,
} from "../../components/environments";
import { Select } from "../../components/select";
import { reachApi } from "../../api/reachApi";
import { tr } from "../../i18n/core";
import { day } from "../vulnerabilities/parts";

export const ESPOSIZIONI: ExposureBlock[] = ["", "internal", "restricted", "internet", "isolated"];
export const exposureText = (e: ExposureBlock) => tr(`environments.installazioni.esposizione.${e || "ignota"}`);

export type Described = { addresses: InstallationAddress[]; platform_id: string; note: string };
const BLANK: InstallationAddress = { url: "", exposure: "", note: "" };
export const describedOf = (i?: Installation): Described => ({
  addresses: i?.addresses.length ? i.addresses : [BLANK],
  platform_id: i?.platform_id ?? "",
  note: i?.note ?? "",
});
export const describedInput = (d: Described): InstallationInput => ({
  addresses: d.addresses.map((a) => ({ ...a, url: a.url.trim() })).filter((a) => a.url || a.exposure || a.note),
  platform_id: d.platform_id,
  note: d.note.trim(),
});

const MAX = 20;

export function InstallationFields({ v, onChange }: { v: Described; onChange: (d: Described) => void }) {
  const platforms = useQuery({ queryKey: ["reach", "platforms"], queryFn: reachApi.platforms }).data?.items ?? [];
  const set = (n: number, next: Partial<InstallationAddress>) =>
    onChange({ ...v, addresses: v.addresses.map((a, i) => (i === n ? { ...a, ...next } : a)) });
  return (
    <>
      {v.addresses.map((a, n) => (
        <AddressRow
          key={n}
          a={a}
          n={n}
          onChange={(x) => set(n, x)}
          onRemove={() => onChange({ ...v, addresses: v.addresses.filter((_, i) => i !== n) })}
        />
      ))}
      {v.addresses.length < MAX && (
        <span className="basis-full">
          <button
            type="button"
            className="btn btn-quiet py-1 text-[12.5px]"
            onClick={() => onChange({ ...v, addresses: [...v.addresses, BLANK] })}
          >
            {tr("environments.installazioni.add_address")}
          </button>
        </span>
      )}
      {platforms.length > 0 && (
        <label className="flex min-w-0 flex-[0_1_260px] flex-col gap-1">
          <span className="label">{tr("environments.installazioni.piattaforma")}</span>
          <Select
            className="field"
            value={v.platform_id}
            onChange={(e) => onChange({ ...v, platform_id: e.target.value })}
          >
            <option value="">{tr("environments.installazioni.esposizione.ignota")}</option>
            {platforms.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
        <span className="label">{tr("environments.installazioni.nota")}</span>
        <input
          className="field"
          maxLength={2000}
          value={v.note}
          onChange={(e) => onChange({ ...v, note: e.target.value })}
        />
      </label>
      <p className="m-0 basis-full text-[12px] text-muted">{tr("environments.installazioni.exposure_help")}</p>
    </>
  );
}

function AddressRow({
  a,
  n,
  onChange,
  onRemove,
}: {
  a: InstallationAddress;
  n: number;
  onChange: (x: Partial<InstallationAddress>) => void;
  onRemove: () => void;
}) {
  return (
    <div className="flex basis-full flex-wrap items-end gap-3">
      <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
        <span className="label">
          {n === 0
            ? tr("environments.installazioni.indirizzo")
            : tr("environments.installazioni.address_n", { n: n + 1 })}
        </span>
        <input
          className="field"
          type="url"
          maxLength={2000}
          value={a.url}
          onChange={(e) => onChange({ url: e.target.value })}
          placeholder="https://"
        />
      </label>
      <label className="flex min-w-0 flex-[0_1_240px] flex-col gap-1">
        <span className="label">
          {n === 0
            ? tr("environments.installazioni.esposizione")
            : tr("environments.installazioni.who_reaches_n", { n: n + 1 })}
        </span>
        <Select
          className="field"
          value={a.exposure}
          onChange={(e) => onChange({ exposure: e.target.value as ExposureBlock })}
        >
          {ESPOSIZIONI.map((e) => (
            <option key={e} value={e}>
              {exposureText(e)}
            </option>
          ))}
        </Select>
      </label>
      {n > 0 && (
        <button
          type="button"
          className="btn btn-quiet"
          aria-label={tr("environments.installazioni.remove_address_n", { n: n + 1 })}
          onClick={onRemove}
        >
          {tr("environments.installazioni.remove_address")}
        </button>
      )}
    </div>
  );
}

export function Dettagli({
  i,
  pending,
  onSave,
  onClose,
}: {
  i: Installation;
  pending: boolean;
  onSave: (x: InstallationInput) => void;
  onClose: () => void;
}) {
  const [v, setV] = useState(() => describedOf(i));
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        onSave(describedInput(v));
      }}
    >
      <InstallationFields v={v} onChange={setV} />
      <button className="btn btn-primary" disabled={pending}>
        {tr("environments.installazioni.salva")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {tr("environments.installazioni.annulla")}
      </button>
    </form>
  );
}

/** Gli indirizzi in lettura: il primo sempre, gli altri con chi li raggiunge. */
export function Addresses({ i }: { i: Installation }) {
  const list = i.addresses.filter((a) => a.url);
  if (list.length === 0) return <span className="text-muted">{tr("environments.installazioni.no_address")}</span>;
  return (
    <span className="flex flex-col gap-0.5">
      {list.map((a, n) => (
        <span key={n}>
          <a href={a.url} target="_blank" rel="noreferrer" className="break-all">
            {a.url}
          </a>
          {list.length > 1 && <span className="text-muted"> · {exposureText(a.exposure)}</span>}
        </span>
      ))}
    </span>
  );
}

/** Chi ha detto dove gira e chi la raggiunge, quando non è stata una persona. */
export function SaidByPipeline({ i }: { i: Installation }) {
  const said = [
    ...i.addresses.flatMap((a) => [a.url && (a.from ?? "person"), a.exposure && (a.said ?? "person")]),
    i.platform && (i.platform_said || "person"),
  ].filter(Boolean);
  if (!i.declared_at || !said.includes("pipeline")) return null;
  return (
    <span className="text-[12px] text-muted">
      {tr(
        said.includes("person")
          ? "environments.installazioni.partly_pipeline"
          : "environments.installazioni.from_pipeline",
        { day: day(i.declared_at) },
      )}
    </span>
  );
}
