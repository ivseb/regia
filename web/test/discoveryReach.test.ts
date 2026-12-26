import assert from "node:assert/strict";
import { test } from "node:test";
import type { Lookup, ReachApp } from "../src/api/discoveryAssistantApi.ts";
import { reachesToSend, roads } from "../src/pages/discovery/reachPath.ts";

const app = (id: string, level: number, from = "", verdict?: ReachApp["verdict"]): ReachApp => ({
  id,
  name: id,
  level,
  from,
  verdict,
});

test("each neighbour of the start opens its own road, with everything reached from there", () => {
  const apps = [app("core", 0), app("gate", 1, "core"), app("bus", 1, "core"), app("portal", 2, "gate")];
  apps.push(app("story", 2, "bus"), app("site", 3, "story"));
  assert.deepEqual(
    roads(apps).map((road) => road.map((a) => a.id)),
    [["core"], ["gate", "portal"], ["bus", "story", "site"]],
  );
  assert.deepEqual(roads([]), []);
});

test("only finished searches with something to change can follow a request, newest first", () => {
  const lookup = (id: string, asked: string, state: Lookup["state"], verdict: ReachApp["verdict"]) =>
    ({
      id,
      asked,
      state,
      result: { reach: { apps: [app("a", 0, "", verdict)], links: [], decide: [] } },
    }) as unknown as Lookup;
  const question = { id: "q", asked: "9", state: "done", result: {} } as unknown as Lookup;
  const list = [
    lookup("old", "1", "done", "change"),
    lookup("same", "3", "done", "same"),
    lookup("running", "4", "running", "change"),
    question,
    lookup("new", "2", "done", "change"),
  ];
  assert.deepEqual(
    reachesToSend(list).map((l) => l.id),
    ["new", "old"],
  );
});
