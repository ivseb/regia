// Scelta di normativa e requisiti per nome (verifica di usabilità, G30): al posto delle righe
// «dora:Art. 9 parziale» scritte a mano nei requisiti coperti da un controllo e dei riferimenti
// separati da virgola nelle regole di applicabilità. Le voci vengono dalla versione pubblicata
// della normativa; si propongono solo i requisiti valutabili (le foglie, non capi e allegati).
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { grcApi, type ItemView } from "../grcApi";
import { OptionSelect, type Opt } from "../select";
import { tr } from "../i18n/core";
import { FrameworkTag } from "./grc-ui";

/** Normative con una versione pubblicata, prima le attive. */
export function useFrameworks() {
  const lib = useQuery({ queryKey: ["grc", "library"], queryFn: grcApi.library, staleTime: 60_000 });
  const list = (lib.data?.frameworks ?? []).filter((f) => f.current);
  list.sort((a, b) => Number(b.status === "active") - Number(a.status === "active") || a.name.localeCompare(b.name));
  return { list, error: lib.error, loading: lib.isPending };
}

/** Requisiti valutabili della versione pubblicata di una normativa. */
export function useFrameworkItems(key: string) {
  const fw = useQuery({
    queryKey: ["grc", "framework", key, false],
    queryFn: () => grcApi.framework(key),
    enabled: !!key,
    staleTime: 60_000,
  });
  const items: ItemView[] = (fw.data?.items ?? []).filter((i) => i.assessable);
  return { items, error: fw.error, loading: !!key && fw.isPending };
}

export const itemOpt = (i: ItemView): Opt => ({ value: i.ref, label: i.title ? `${i.ref} · ${i.title}` : i.ref });

type FrameworkSelectProps = {
  value: string;
  onChange: (key: string) => void;
  noneLabel?: string;
  disabled?: boolean;
  "aria-label"?: string;
  "data-testid"?: string;
};

/** Normativa per nome (la chiave resta come dettaglio). Una chiave non più pubblicata resta scelta. */
export function FrameworkSelect({ value, onChange, noneLabel, disabled, ...rest }: FrameworkSelectProps) {
  const { list } = useFrameworks();
  const opts: Opt[] = list.map((f) => ({ value: f.key, label: f.name, detail: f.key }));
  if (value && !opts.some((o) => o.value === value)) opts.unshift({ value, label: value });
  return (
    <OptionSelect
      value={value}
      onChange={onChange}
      options={opts}
      noneLabel={noneLabel}
      disabled={disabled}
      memory="normativa"
      {...rest}
    />
  );
}

type RequirementSelectProps = {
  framework: string;
  disabled?: boolean;
  placeholder?: string;
  "aria-label"?: string;
  "data-testid"?: string;
} & (
  | { multiple?: false; value: string; onChange: (ref: string) => void }
  | { multiple: true; value: string[]; onChange: (refs: string[]) => void }
);

/** Requisiti della normativa, con ricerca su riferimento e titolo; i riferimenti che non esistono più restano visibili. */
export function RequirementSelect(props: RequirementSelectProps) {
  const { items } = useFrameworkItems(props.framework);
  const opts = items.map(itemOpt);
  const chosen = props.multiple ? props.value : props.value ? [props.value] : [];
  for (const r of chosen) if (!opts.some((o) => o.value === r)) opts.push({ value: r, label: r });
  const common = {
    options: opts,
    disabled: props.disabled || !props.framework,
    placeholder: props.placeholder,
    "aria-label": props["aria-label"],
    "data-testid": props["data-testid"],
  };
  return props.multiple ? (
    <OptionSelect {...common} multiple value={props.value} onChange={props.onChange} />
  ) : (
    <OptionSelect {...common} value={props.value} onChange={props.onChange} />
  );
}

export type ReqRow = { ref: string; framework: string; req_ref: string; title: string; partial: boolean };

/**
 * Elenco di requisiti normativi scelti per nome (normativa → requisiti), con «parziale» se serve e
 * «togli»: al posto dei codici «dora:Art. 12» scritti a mano (nuovo controllo, requisiti coperti,
 * riferimenti normativi di un requisito di progetto).
 */
export function RequirementRows({
  rows,
  onChange,
  partial = true,
}: {
  rows: ReqRow[];
  onChange: (rows: ReqRow[]) => void;
  partial?: boolean;
}) {
  return (
    <>
      <ul className="m-0 flex list-none flex-col p-0">
        {rows.map((r) => (
          <li key={r.ref} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-1.5">
            <FrameworkTag k={r.framework} title={r.framework} />
            <span className="font-mono text-[12px]">{r.req_ref}</span>
            <span className="min-w-0 flex-1">{r.title}</span>
            {partial && (
              <label className="flex items-center gap-1.5 text-[12.5px]">
                <input
                  type="checkbox"
                  checked={r.partial}
                  onChange={(e) =>
                    onChange(rows.map((x) => (x.ref === r.ref ? { ...x, partial: e.target.checked } : x)))
                  }
                />
                {tr("governance.compliancesections.parziale")}
              </label>
            )}
            <button
              type="button"
              className="text-[12.5px] text-muted hover:text-danger"
              onClick={() => onChange(rows.filter((x) => x.ref !== r.ref))}
            >
              {tr("selettori.togli")}
            </button>
          </li>
        ))}
        {rows.length === 0 && (
          <li className="py-1.5 text-muted">{tr("governance.compliancesections.nessun_requisito_collegato")}</li>
        )}
      </ul>
      <AddRequirements
        partial={partial}
        onAdd={(add) => onChange([...rows, ...add.filter((a) => !rows.some((r) => r.ref === a.ref))])}
      />
    </>
  );
}

/** Normativa → requisiti (anche più d'uno), con «parziale»: si aggiungono all'elenco del controllo. */
export function AddRequirements({
  onAdd,
  partial: withPartial = true,
}: {
  onAdd: (rows: ReqRow[]) => void;
  partial?: boolean;
}) {
  const [fw, setFw] = useState("");
  const [refs, setRefs] = useState<string[]>([]);
  const [partial, setPartial] = useState(false);
  const { items } = useFrameworkItems(fw);
  return (
    <div className="flex flex-wrap items-end gap-2">
      <label className="flex w-56 flex-col gap-1">
        <span className="label text-muted">{tr("governance.compliance.normativa")}</span>
        <FrameworkSelect
          value={fw}
          onChange={(v) => {
            setFw(v);
            setRefs([]);
          }}
          aria-label={tr("governance.compliance.normativa")}
          data-testid="scegli-normativa"
        />
      </label>
      <label className="flex min-w-[240px] flex-1 flex-col gap-1">
        <span className="label text-muted">{tr("selettori.req.requisiti")}</span>
        <RequirementSelect
          framework={fw}
          multiple
          value={refs}
          onChange={setRefs}
          placeholder={fw ? tr("selettori.req.cerca") : tr("selettori.req.primaNormativa")}
          aria-label={tr("selettori.req.requisiti")}
          data-testid="scegli-requisiti"
        />
      </label>
      {withPartial && (
        <label className="flex items-center gap-1.5 pb-2 text-[12.5px]">
          <input type="checkbox" checked={partial} onChange={(e) => setPartial(e.target.checked)} />
          {tr("governance.compliancesections.parziale")}
        </label>
      )}
      <button
        type="button"
        className="btn"
        disabled={!fw || refs.length === 0}
        onClick={() => {
          onAdd(
            refs.map((r) => {
              const it = items.find((i) => i.ref === r);
              return { ref: `${fw}:${r}`, framework: fw, req_ref: r, title: it?.title ?? "", partial };
            }),
          );
          setRefs([]);
          setPartial(false);
        }}
      >
        {tr("selettori.aggiungi")}
      </button>
    </div>
  );
}
