"""Volatile jobs, one page at a time. Run one ASGI process behind mTLS."""

import asyncio
import re
import secrets
from concurrent.futures import ThreadPoolExecutor
from contextlib import asynccontextmanager
from time import monotonic

from starlette.applications import Starlette
from starlette.responses import JSONResponse, Response
from starlette.routing import Route

from reader import build_model, pages, MAX_TEXT

MAX_BYTES = 16 << 20
MAX_JOBS = 6
TTL = 600
jobs = {}
tasks = set()


def expire():
    for key, job in list(jobs.items()):
        if monotonic() - job["seen"] > TTL:
            del jobs[key]


async def collect():
    while True:
        await asyncio.sleep(15)
        expire()


@asynccontextmanager
async def lifespan(app):
    with ThreadPoolExecutor(max_workers=1) as pool:
        app.state.pool = pool
        app.state.model = await asyncio.get_running_loop().run_in_executor(pool, build_model)
        cleaner = asyncio.create_task(collect())
        try:
            yield
        finally:
            jobs.clear()
            cleaner.cancel()
            await asyncio.gather(cleaner, *tasks, return_exceptions=True)


async def read(app, key, job, data):
    loop = asyncio.get_running_loop()
    stream = pages(data, app.state.model)
    del data
    rows = []
    size = 0
    try:
        # Only enqueue one page per job, so a long scan cannot starve the next user.
        job["total"] = await loop.run_in_executor(app.state.pool, next, stream, None)
        for _ in range(job["total"]):
            if key not in jobs:
                return
            row = await loop.run_in_executor(app.state.pool, next, stream, None)
            size += len(row["text"])
            if size > MAX_TEXT:
                raise ValueError("size")
            rows.append(row)
            job["done"] = len(rows)
        if not any(row["text"].strip() for row in rows):
            raise ValueError("empty")
        job.update(state="ready", pages=rows)
    except Exception as exc:
        # Exceptions from parsers may contain text from the document.
        code = str(exc) if isinstance(exc, ValueError) and str(exc) in ("size", "empty") else "invalid"
        job.update(state="failed", reason=code)
    finally:
        await loop.run_in_executor(app.state.pool, stream.close)


async def handle(request):
    owner = request.headers.get("x-owner", "")
    if not re.fullmatch("[0-9a-f]{64}", owner):
        return Response(status_code=403)
    expire()
    if request.method == "POST":
        size = request.headers.get("content-length", "")
        if not size.isdecimal() or not 1 <= int(size) <= MAX_BYTES:
            return Response(status_code=413)
        if max(len(jobs), len(tasks)) >= MAX_JOBS or any(j["owner"] == owner for j in jobs.values()):
            return Response(status_code=429)
        key = secrets.token_hex(16)
        job = dict(owner=owner, seen=monotonic(), state="reading", total=0, done=0)
        jobs[key] = job
        try:
            data = await asyncio.wait_for(request.body(), 25)
        except Exception:
            jobs.pop(key, None)
            return Response(status_code=400)
        task = asyncio.create_task(read(request.app, key, job, data))
        tasks.add(task)
        task.add_done_callback(tasks.discard)
        return JSONResponse({"id": key}, status_code=202)
    key = request.path_params["key"]
    job = jobs.get(key)
    if not job or job["owner"] != owner:
        return Response(status_code=404)
    if request.method == "DELETE":
        del jobs[key]
        return Response(status_code=204)
    job["seen"] = monotonic()
    return JSONResponse({k: v for k, v in job.items() if k not in ("owner", "seen")})


app = Starlette(lifespan=lifespan, routes=[
    Route("/jobs", handle, methods=["POST"]),
    Route("/jobs/{key}", handle, methods=["GET", "DELETE"]),
])
