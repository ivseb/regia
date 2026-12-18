// Richiesta o progetto scelti per nome nella finanza (verifica di usabilità, G18 e G30): al posto dei
// campi «chiave, es. DEM-12». Il valore può arrivare anche come chiave (dal link «?richiesta=DEM-12»):
// il nome si legge una volta dall'elemento, poi il selettore lavora con gli id come sempre.
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { EntitySelect } from "../../select";

/** I tipi a cui si legano budget, costi, ore ed earned value. */
export const FINANCE_TYPES = ["business_request", "project"];
/** Costi e ore si registrano anche sui work package. */
export const COST_TYPES = [...FINANCE_TYPES, "work_package"];

const looksLikeKey = (v: string) => /^[A-Za-z][A-Za-z0-9_]*-\d+$/.test(v);

type Props = {
  value: string;
  onChange: (v: string) => void;
  types?: string[];
  noneLabel?: string;
  required?: boolean;
  className?: string;
  placeholder?: string;
  "aria-label"?: string;
  "data-testid"?: string;
};

export function ElementPick({ value, onChange, types = FINANCE_TYPES, ...rest }: Props) {
  const isKey = looksLikeKey(value);
  const el = useQuery({
    queryKey: ["element", value],
    queryFn: () => api.element(value),
    enabled: isKey,
    staleTime: 60_000,
    retry: false,
  });
  const e = el.data?.element;
  const hints = isKey && e ? { [value]: `${e.key} ${e.title}` } : undefined;
  return (
    <EntitySelect
      kind="element"
      types={types}
      memory="finanza-elemento"
      value={value}
      hints={hints}
      onChange={onChange}
      {...rest}
    />
  );
}
