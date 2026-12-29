// Ciò che la pagina di una richiesta mostra di lato: i dati principali e tutto ciò che manca, in un elenco solo.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import { tabApi, type SummaryAction } from "../../api/summaryApi";
import { date, euroRange } from "../../components/ui";
import { isEmpty, readOnlyReason } from "../../components/fields";
import type { Remedy } from "../../components/Remedy";
import { withoutBlocked } from "../../lib/block";
import { useT } from "../../i18n/react";
import { useDrivers } from "../../components/drivers";

const summaryKey = (key: string) => ["element", key, "summary"];

/** La sintesi della richiesta: una lettura sola per tutta la pagina. */
export function useRequestSummary(detail: ElementDetail) {
  const key = detail.element.key || detail.element.id;
  return useQuery({ queryKey: summaryKey(key), queryFn: () => tabApi.request(key) });
}

/** Una modifica alle domande o alla stima: dopo, la pagina si rilegge. */
export function useRequestChange<T>(detail: ElementDetail, run: (v: T) => Promise<void>) {
  const cache = useQueryClient();
  const key = detail.element.key || detail.element.id;
  return useMutation({
    mutationFn: run,
    onSettled: () => cache.invalidateQueries({ queryKey: ["element", key] }),
  });
}

/** `remedy` dice dove si compila; `tab` la scheda da aprire prima, se il dato non sta già qui di lato. */
export type RequestFact = { id: string; label: string; value: string; note?: string; remedy: Remedy; tab?: "details" };

export function useRequestFacts(detail: ElementDetail): RequestFact[] {
  const t = useT();
  const drivers = useDrivers();
  const d = detail.demand;
  const names = (...roles: string[]) =>
    [...new Set(detail.stakeholders.filter((s) => roles.includes(s.role) && s.name).map((s) => s.name))].join(", ");
  const data = { remedy: { kind: "estimate" }, tab: "details" as const };
  const hasEstimate = d?.estimate_low_cents != null || d?.estimate_high_cents != null;
  return [
    {
      id: "estimate",
      label: t("whatIsAsked.f.estimate"),
      value: hasEstimate ? euroRange(d?.estimate_low_cents, d?.estimate_high_cents) : "",
      ...data,
    },
    {
      id: "desired",
      label: t("whatIsAsked.f.desired"),
      value: d?.desired_date ? date(d.desired_date) : "",
      note: d?.regulatory_deadline ? t("requestPage.deadline", { date: date(d.regulatory_deadline) }) : undefined,
      ...data,
    },
    { id: "driver", label: t("whatIsAsked.f.driver"), value: d?.driver ? drivers.name(d.driver) : "", ...data },
    {
      id: "unit",
      label: t("whatIsAsked.f.unit"),
      value: d?.requesting_unit ?? "",
      note: names("requester", "business_owner") || undefined,
      ...data,
    },
    {
      id: "sponsor",
      label: t("whatIsAsked.f.sponsor"),
      value: names("sponsor"),
      remedy: { kind: "roles", target: "sponsor" },
    },
  ];
}

/** Tutto ciò che manca, una voce per riga: prima ciò che tocca a chi guarda, in fondo i dati da indicare. */
export function missingOf(detail: ElementDetail, facts: RequestFact[], server: SummaryAction[]) {
  const { rest, blocked } = withoutBlocked(server.filter((a) => a.kind !== "decision"));
  const open = readOnlyReason(detail) === null;
  // Stima a parte: se serve la chiede già il server.
  const data: { label: string; remedy: Remedy; tab?: "details" }[] = open
    ? [
        ...facts.filter((f) => !f.value && f.id !== "estimate"),
        ...(detail.custom_fields ?? [])
          .filter((f) => f.visible && !f.archived && f.data_type === "enum" && isEmpty(f.value))
          .map((f) => ({ label: f.name, remedy: { kind: "field", target: f.key } })),
      ]
    : [];
  const rows: SummaryAction[] = [...rest.filter((a) => a.mine), ...rest.filter((a) => !a.mine)];
  if (data.length > 0)
    rows.push({
      kind: "data",
      count: data.length,
      detail: data.map((x) => x.label).join(", "),
      tab: data[0].tab,
      remedy: data[0].remedy,
    });
  const count = rows.reduce((n, a) => n + (a.kind === "data" || a.kind === "questions" ? (a.count ?? 1) : 1), 0);
  return { rows, count, blocked };
}
