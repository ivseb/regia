// Scelta di normativa e requisiti per nome (verifica di usabilità, G30): al posto delle righe
// «dora:Art. 9 parziale» scritte a mano nei requisiti coperti da un controllo e dei riferimenti
// separati da virgola nelle regole di applicabilità. Le voci vengono dalla versione pubblicata
// della normativa; si propongono solo i requisiti valutabili (le foglie, non capi e allegati).
import { useQuery } from "@tanstack/react-query";
import { grcApi, type ItemView } from "../grcApi";
import { OptionSelect, type Opt } from "../select";

/** Normative con una versione pubblicata, prima le attive. */
export function useFrameworks() {
  const lib = useQuery({ queryKey: ["grc", "library"], queryFn: grcApi.library, staleTime: 60_000 });
  const list = (lib.data?.frameworks ?? []).filter((f) => f.current);
  list.sort((a, b) => Number(b.status === "active") - Number(a.status === "active") || a.name.localeCompare(b.name));
  return { list, error: lib.error, loading: lib.isPending };
}

/** Requisiti valutabili della versione pubblicata di una normativa. */
export function useFrameworkItems(key: string) {
  const fw = useQuery({ queryKey: ["grc", "framework", key, false], queryFn: () => grcApi.framework(key), enabled: !!key, staleTime: 60_000 });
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
  return <OptionSelect value={value} onChange={onChange} options={opts} noneLabel={noneLabel} disabled={disabled} memory="normativa" {...rest} />;
}

type RequirementSelectProps = {
  framework: string;
  disabled?: boolean;
  placeholder?: string;
  "aria-label"?: string;
  "data-testid"?: string;
} & ({ multiple?: false; value: string; onChange: (ref: string) => void } | { multiple: true; value: string[]; onChange: (refs: string[]) => void });

/** Requisiti della normativa, con ricerca su riferimento e titolo; i riferimenti che non esistono più restano visibili. */
export function RequirementSelect(props: RequirementSelectProps) {
  const { items } = useFrameworkItems(props.framework);
  const opts = items.map(itemOpt);
  const chosen = props.multiple ? props.value : props.value ? [props.value] : [];
  for (const r of chosen) if (!opts.some((o) => o.value === r)) opts.push({ value: r, label: r });
  const common = { options: opts, disabled: props.disabled || !props.framework, placeholder: props.placeholder, "aria-label": props["aria-label"], "data-testid": props["data-testid"] };
  return props.multiple ? (
    <OptionSelect {...common} multiple value={props.value} onChange={props.onChange} />
  ) : (
    <OptionSelect {...common} value={props.value} onChange={props.onChange} />
  );
}
