import { test } from "node:test";
import assert from "node:assert/strict";
import { createServer } from "node:http";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { pipelineExample } from "../src/pages/devsecops/pipelineExample.ts";

test("CLI e passo GitHub Actions inviano lo stesso JSON a un ricevitore isolato", async () => {
  const results: unknown[] = [];
  const server = createServer(async (req, res) => {
    if (
      req.url !== "/api/v1/devsecops/pipeline-checks" ||
      req.method !== "POST" ||
      req.headers.authorization !== "Bearer synthetic" ||
      req.headers["content-type"] !== "application/json"
    ) {
      res.writeHead(400);
      res.end();
      return;
    }
    let raw = "";
    for await (const part of req) raw += part;
    results.push(JSON.parse(raw));
    res.end("{}");
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  try {
    const addr = server.address();
    assert.ok(addr && typeof addr === "object");
    for (const github of [false, true]) {
      const file = pipelineExample("demo/shop", ["shop-api", "shop-web"], "ARC-12", github, "prod-a", "1.2.0");
      if (github) {
        assert.match(file, /^on: workflow_dispatch$/m);
        assert.match(file, /secrets\.REGIA_TOKEN/);
      }
      const run = github ? file.split("        run: |\n")[1].replace(/^ {10}/gm, "") : file;
      await promisify(execFile)("sh", ["-c", run], {
        env: { PATH: process.env.PATH, REGIA_URL: "http://127.0.0.1:" + addr.port, REGIA_TOKEN: "synthetic" },
        timeout: 10000,
      });
    }
    const expected = ["shop-api", "shop-web"].map((name) => ({
      format: "regia.devsecops/v1",
      service: { name, repository: "demo/shop", application: "ARC-12" },
      environment: "prod-a",
      version: "1.2.0",
    }));
    assert.deepEqual(results, [...expected, ...expected]);
  } finally {
    server.close();
  }
});

test("niente comandi per dati incompleti o ambigui", () => {
  for (const name of ["", "a b", "a/b", "a\nb", "a'b", "a$"]) {
    assert.equal(pipelineExample("team/shop", [name], "", false), "");
  }
  assert.equal(pipelineExample("org/shop", ["shop", "SHOP"], "", true), "");
  assert.equal(pipelineExample("org/shop", ["shop"], "", true, "pre"), "");
  assert.equal(pipelineExample("org/shop", ["shop"], "", false, "pre", "2.1.1").includes('"application"'), false);
});
