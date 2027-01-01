// I nomi delle prove possono contenere dati della sessione: nel riepilogo bastano file e riga.
import { appendFileSync, mkdirSync, writeFileSync } from "node:fs";
import { relative } from "node:path";
import type { Reporter, Suite, FullConfig } from "@playwright/test/reporter";

export default class Metrics implements Reporter {
  private tests: ReturnType<Suite["allTests"]> = [];

  onBegin(_config: FullConfig, suite: Suite) {
    this.tests = suite.allTests();
  }

  onEnd() {
    const shard = process.env.E2E_SHARD;
    const rows = this.tests.map((test) => ({
      id: test.id,
      file: relative(process.cwd(), test.location.file),
      line: test.location.line,
      outcome: test.outcome(),
      attempts: test.results.length,
      ms: test.results.reduce((sum, result) => sum + result.duration, 0),
    }));
    mkdirSync("test-results", { recursive: true });
    writeFileSync("test-results/" + (shard ?? "catalog") + ".json", JSON.stringify(rows));
    if (!shard) return;
    const flaky = rows.filter((row) => row.outcome === "flaky");
    if (flaky.length) writeFileSync("test-results/flaky", "1");
    const counts = ["expected", "flaky", "unexpected", "skipped"].map(
      (status) => rows.filter((row) => row.outcome === status).length,
    );
    const location = (row: (typeof rows)[number]) =>
      "- " + row.file + ":" + row.line + " · " + (row.ms / 1000).toFixed(1) + " s · " + row.attempts + " tentativi";
    const lines = [
      "### Gruppo " + shard,
      "Esito atteso, instabili, fallite, saltate — " + counts.join(" / "),
      "",
      "#### Prove instabili",
      ...flaky.map(location),
      "",
      "#### Dieci prove più lente",
      ...rows
        .sort((a, b) => b.ms - a.ms)
        .slice(0, 10)
        .map(location),
      "",
    ];
    if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, lines.join("\n"));
  }
}
