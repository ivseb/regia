import assert from "node:assert/strict";
import { test } from "node:test";
import type { PortfolioProject } from "../src/api/projectsApi.ts";
import { activeFilter, matches, type PortfolioFilter } from "../src/pages/projects/portfolioFilter.ts";

const filter = (x: Partial<PortfolioFilter>): PortfolioFilter => ({
  program: "",
  signal: "",
  area: "",
  text: "",
  ...x,
});
const project = (key: string, program?: string) =>
  ({ key, title: key, signal: "red", signals: {}, program: program ? { id: program } : null }) as PortfolioProject;

test("a program that left the menu no longer filters", () => {
  const open = [project("PRJ-1"), project("PRJ-2", "p2")];
  const shown = (program: string, programs: { id: string }[]) =>
    open.filter((p) => matches(p, activeFilter(filter({ program, signal: "red" }), programs))).map((p) => p.key);
  assert.deepEqual(shown("closed", [{ id: "p2" }]), ["PRJ-1", "PRJ-2"]);
  assert.deepEqual(shown("closed", []), ["PRJ-1", "PRJ-2"]);
  assert.deepEqual(shown("-", []), ["PRJ-1", "PRJ-2"]);
  assert.deepEqual(shown("p2", [{ id: "p2" }]), ["PRJ-2"]);
  assert.deepEqual(shown("-", [{ id: "p2" }]), ["PRJ-1"]);
});
