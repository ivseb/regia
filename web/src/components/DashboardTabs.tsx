import { useQuery } from "@tanstack/react-query";
import { useRouterState } from "@tanstack/react-router";
import { indicatorsApi } from "../api/indicatorsApi";
import { useT } from "../i18n/react";
import { DASHBOARD_TABS } from "../nav";
import { PageTabs } from "./portfolio-ui";

/** Il riepilogo degli indicatori della persona: lo usano le schede del cruscotto e la riga dei fuori soglia. */
export const useIndicatorSummary = () =>
  useQuery({ queryKey: ["indicators-summary"], queryFn: indicatorsApi.summary, retry: false });

/**
 * Schede del cruscotto: Cruscotto, Monitoraggio per eccezione e Indicatori. Le ultime due compaiono quando hanno
 * qualcosa da mostrare a questa persona; chi configura gli indicatori ha sempre la loro.
 */
export function DashboardTabs() {
  const t = useT();
  const path = useRouterState({ select: (s) => s.location.pathname });
  const { data: s, isError } = useIndicatorSummary();
  const measured = !!s && s.total > s.nodata;
  const shown: Record<string, boolean> = {
    "/monitoring": isError || measured || !!s?.projects,
    "/indicators": isError || measured || !!s?.can_configure,
  };
  return (
    <PageTabs
      paths={DASHBOARD_TABS.filter((to) => to === path || (shown[to] ?? true))}
      label={t("shell.nav.dashboard")}
    />
  );
}
