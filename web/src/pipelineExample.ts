// I valori entrano nel corpo JSON di curl. Nessuna interpolazione di testo libero nel comando.
export function pipelineExample(
  repository: string,
  services: string[],
  application: string,
  github: boolean,
  environment = "",
  version = "",
): string {
  if (!!environment !== !!version || [environment, version].some((v) => v && !/^[\w.-]{1,120}$/.test(v))) return "";
  if (
    !/^[\w.-]+(?:\/[\w.-]+)+$/.test(repository) ||
    repository.length > 300 ||
    !services.length ||
    services.length > 20 ||
    services.some((s) => !/^[A-Za-z0-9][A-Za-z0-9_.-]{0,199}$/.test(s)) ||
    new Set(services.map((s) => s.toLowerCase())).size !== services.length ||
    (application && !/^[\w.-]{1,120}$/.test(application))
  )
    return "";
  const commands = services.map((name) => {
    const body = JSON.stringify({
      format: "regia.devsecops/v1",
      ...(version ? { environment, version } : {}),
      service: { name, repository, ...(application ? { application } : {}) },
    });
    return [
      "curl --fail-with-body --silent --show-error --max-time 30 \\",
      '  -H "Authorization: Bearer $REGIA_TOKEN" -H "Content-Type: application/json" \\',
      "  -d '" + body + "' \\",
      '  "$REGIA_URL/api/v1/devsecops/pipeline-checks"',
      "echo",
    ].join("\n");
  });
  const cli = ["set -eu", ...commands].join("\n");
  if (!github) return cli;
  return [
    "name: Regia",
    "on: workflow_dispatch",
    "permissions: {}",
    "jobs:",
    "  regia:",
    "    runs-on: ubuntu-24.04",
    "    steps:",
    "      - name: Regia",
    "        env:",
    "          REGIA_TOKEN: ${{ secrets.REGIA_TOKEN }}",
    "          REGIA_URL: ${{ secrets.REGIA_URL }}",
    "        run: |",
    ...cli.split("\n").map((line) => "          " + line),
  ].join("\n");
}
