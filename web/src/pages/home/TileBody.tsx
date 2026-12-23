// Il contenuto di un riquadro dal suo nome: uno di quelli pronti o un grafico salvato.
import type { ViewKey } from "../../api/homeApi";
import { useT } from "../../i18n/react";
import { fromSaved } from "../../lib/charts";
import type { ReadyTile } from "../../lib/home";
import type { SavedView } from "../../views/viewsApi";
import { ChartTile } from "./tiles/ChartTile";
import { Deadlines, OverviewNumbers } from "./tiles/overview";
import { ProjectsList, ProjectsMilestones, ProjectsNumbers, ProjectsSpent, TeamLoad } from "./tiles/projects";
import { ReleasesByApplication, ReleasesNext, ReleasesNumbers, ReleasesRate, ReleasesStops } from "./tiles/releases";
import { requestChart, RequestsNumbers, RequestsOldest } from "./tiles/requests";
import {
  SecurityExceptions,
  SecurityFirst,
  SecurityNumbers,
  SecurityTrend,
  vulnerabilityChart,
} from "./tiles/security";

const BODY: Record<ReadyTile, (p: { views: ViewKey[] }) => React.ReactNode> = {
  overview_numbers: OverviewNumbers,
  deadlines: Deadlines,
  requests_numbers: RequestsNumbers,
  requests_phase: () => <ChartTile spec={requestChart("count", "phase")} />,
  requests_months: () => <ChartTile spec={requestChart("count", "month")} />,
  requests_oldest: RequestsOldest,
  requests_team: () => <ChartTile spec={requestChart("age", "team")} />,
  projects_numbers: ProjectsNumbers,
  projects_trouble: () => <ProjectsList trouble />,
  projects_all: () => <ProjectsList />,
  projects_spent: ProjectsSpent,
  projects_milestones: ProjectsMilestones,
  projects_load: TeamLoad,
  releases_numbers: ReleasesNumbers,
  releases_next: ReleasesNext,
  releases_rate: ReleasesRate,
  releases_stops: ReleasesStops,
  releases_applications: ReleasesByApplication,
  security_numbers: SecurityNumbers,
  security_first: SecurityFirst,
  security_trend: SecurityTrend,
  security_applications: () => <ChartTile spec={vulnerabilityChart} />,
  security_exceptions: SecurityExceptions,
};

export function ReadyBody({ id, views }: { id: ReadyTile; views: ViewKey[] }) {
  const Body = BODY[id];
  return <Body views={views} />;
}

export function SavedBody({ chart }: { chart: SavedView | undefined }) {
  const t = useT();
  return chart ? (
    <ChartTile spec={fromSaved(chart)} saved={chart.id} />
  ) : (
    <p className="m-0 text-muted">{t("home.chartGone")}</p>
  );
}
