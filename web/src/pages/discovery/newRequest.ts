import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { aiApi, type TriageField } from "../../api/aiApi";
import { fieldsApi, type FieldView } from "../../api/fieldsApi";
import { defaultsOf, formFacts, isEmpty, payloadOf, visibleIn } from "../../components/fields";
import { useDrivers } from "../../components/drivers";
import { useSponsor } from "../../components/sponsor";
import { parseAmount } from "../../lib/money";
import { useMe } from "../../shell";
import { proposalText, type Desk, type Entry } from "./model";

const TYPE = "business_request";
/** I dati principali della richiesta, nell'ordine in cui si leggono. */
export const MAIN = ["unit", "sponsor", "driver", "desired_date", "estimate"] as const;
export type Main = (typeof MAIN)[number];
type Values = { unit: string; driver: string; desired_date: string; low: string; high: string };

/** Un campo che si completa qui: non i testi che il documento ha già compilato, né quelli calcolati. */
const toComplete = (f: FieldView, filled: string[]) =>
  !f.archived && f.data_type !== "computed" && !filled.includes(f.key);

/**
 * La richiesta che sta per nascere: ciò che il documento dice già, ciò che l'AI propone leggendolo e ciò che scrive la
 * persona. Quello che si vede nel modulo è quello che parte.
 */
export function useNewRequest(d: Desk, entry: Entry) {
  const c = entry.content;
  const text = proposalText(c);
  const drivers = useDrivers();
  const home = useMe().data?.active_tenant?.owner_units?.mine ?? [];
  const query = useQuery({ queryKey: ["type-fields", TYPE], queryFn: () => fieldsApi.typeFields(TYPE) });
  const fields = useMemo(() => {
    const filled = c.fields?.map((f) => f.key) ?? [];
    return (query.data?.items ?? []).filter((f) => toComplete(f, filled));
  }, [query.data, c.fields]);
  // La stessa bozza si rilegge una volta sola: riaprire la pagina non costa un'altra lettura.
  const ai = useQuery({
    queryKey: ["discovery", "proposed", d.tenant, d.member, entry.id, entry.version],
    queryFn: () => aiApi.triage(TYPE, c.title, text, undefined, "fields"),
    enabled: d.view.ai && !!c.document && c.title.trim().length > 2,
    staleTime: Infinity,
    gcTime: 60 * 60_000,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const proposed = (key: string): TriageField | undefined => ai.data?.fields.find((f) => f.key === key);
  const [mine, write] = useState<Partial<Values>>({});
  const [own, writeOwn] = useState<Record<string, unknown>>({});
  const said = (key: string) => String(proposed(key)?.value ?? "");
  const values: Values = {
    unit: home.length === 1 ? home[0].id : "",
    driver: said("driver"),
    desired_date: said("desired_date"),
    low: "",
    high: "",
    ...mine,
  };
  const sponsor = useSponsor(values.unit);
  const v = { ...values, sponsor: sponsor.value };
  const custom: Record<string, unknown> = {
    ...defaultsOf(fields),
    ...Object.fromEntries(fields.flatMap((f) => (proposed(f.key) ? [[f.key, proposed(f.key)!.value]] : []))),
    ...own,
  };
  const facts = formFacts(fields, custom, {
    ...(v.driver ? { driver: drivers.words(v.driver) } : {}),
    ...(v.desired_date ? { data_desiderata: [v.desired_date] } : {}),
  });
  const shown = fields.filter((f) => visibleIn(f, facts));
  // In vista i campi da scegliere, quelli obbligatori e i testi che il documento doveva riempire e non ha riempito; gli
  // altri stanno sotto «Altri dati».
  const first = shown.filter(
    (f) =>
      f.data_type === "enum" ||
      f.required_now ||
      f.required_from ||
      (!!c.document && !!f.settings.from_discovery?.length),
  );
  const has: Record<Main, boolean> = {
    unit: !!v.unit,
    sponsor: !!v.sponsor,
    driver: !!v.driver,
    desired_date: !!v.desired_date,
    estimate: !!(v.low || v.high),
  };
  return {
    v,
    custom,
    facts,
    first,
    rest: shown.filter((f) => !first.includes(f)),
    has,
    missing: MAIN.filter((k) => !has[k]).length + first.filter((f) => isEmpty(custom[f.key])).length,
    reading: ai.isFetching,
    failed: ai.isError,
    ready: query.isSuccess,
    error: query.error,
    amount: proposed("amount"),
    /** Lo sponsor suggerito dall'organigramma, finché la persona non lo cambia. */
    sponsor: sponsor.proposal,
    setSponsor: sponsor.set,
    set: (part: Partial<Values>) => write((old) => ({ ...old, ...part })),
    setCustom: (key: string, value: unknown) => writeOwn((old) => ({ ...old, [key]: value })),
    /** La proposta dell'AI per un dato, finché la persona non lo cambia. */
    hint: (key: string) => (key in mine || key in own ? undefined : proposed(key)),
    /** I dati nella forma che il server riceve. */
    payload: () => ({
      unit: v.unit,
      sponsor: v.sponsor,
      request: {
        data: {
          ...(v.driver && { driver: v.driver }),
          ...(v.desired_date && { desired_date: v.desired_date }),
          ...(v.low && { estimate_low_cents: parseAmount(v.low) }),
          ...(v.high && { estimate_high_cents: parseAmount(v.high) }),
        },
        fields: payloadOf(fields, custom, facts),
      },
    }),
  };
}
export type NewRequestDraft = ReturnType<typeof useNewRequest>;
