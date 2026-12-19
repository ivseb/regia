import { test } from "node:test";
import assert from "node:assert/strict";
import { setImmediate } from "node:timers/promises";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { liveRefresh } from "../src/live.ts";

function preview() {
  const client = new QueryClient();
  const live = liveRefresh(client);
  const key = ["discovery", "tenant", "space", "evidence"];
  const reads: { done: (value: number) => void; fail: (reason: Error) => void; signal: AbortSignal }[] = [];
  const observer = new QueryObserver(client, {
    queryKey: key,
    staleTime: Infinity,
    initialData: 0,
    retry: false,
    queryFn: ({ signal }) => new Promise<number>((done, fail) => reads.push({ done, fail, signal })),
  });
  const unsubscribe = observer.subscribe(() => {});
  return {
    client,
    key,
    reads,
    live,
    close() {
      live.stop();
      unsubscribe();
      client.clear();
    },
  };
}

test("live events preserve an active preview and coalesce later changes", async (t) => {
  const { client, key, reads, live, close } = preview();
  t.after(close);
  client.setQueryData(["me"], "tenant");
  for (let i = 0; i < 10; i++) live.refresh();
  assert.equal(reads.length, 1);
  assert.equal(reads[0].signal.aborted, false);
  reads[0].done(1);
  await setImmediate();
  assert.equal(client.getQueryData(key), 1);
  assert.equal(reads.length, 2);
  reads[1].done(10);
  await setImmediate();
  assert.equal(client.getQueryData(key), 10);
  assert.equal(client.getQueryState(["me"])?.isInvalidated, false);
  assert.equal(reads.length, 2);
});

test("stopping live updates drops pending work on tenant switch", async (t) => {
  const { reads, live, close } = preview();
  t.after(close);
  live.refresh();
  live.refresh();
  live.stop();
  reads[0].done(1);
  await setImmediate();
  live.refresh();
  assert.equal(reads.length, 1);
});

test("live events respect explicit cancellation and a newer request", async (t) => {
  const { client, key, reads, live, close } = preview();
  t.after(close);
  live.refresh();
  live.refresh();
  const replacement = client.invalidateQueries({ queryKey: key });
  assert.equal(reads[0].signal.aborted, true);
  reads[1].done(2);
  await replacement;
  await setImmediate();
  assert.equal(reads.length, 2);
  assert.equal(client.getQueryData(key), 2);
});

test("a failed read leaves room for the pending live change", async (t) => {
  const { client, key, reads, live, close } = preview();
  t.after(close);
  live.refresh();
  live.refresh();
  reads[0].fail(new Error("offline"));
  await setImmediate();
  assert.equal(reads.length, 2);
  reads[1].done(2);
  await setImmediate();
  assert.equal(client.getQueryData(key), 2);
});
