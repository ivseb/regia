#!/usr/bin/env python3
"""Genera una proposta Regia con MLX e pesi già disponibili su Apple Silicon."""
import argparse
import json
import os
import time
from pathlib import Path

os.environ["HF_HUB_OFFLINE"] = "1"
os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path)
    parser.add_argument("--model", type=Path, required=True)
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    if not args.model.is_dir() or args.input.stat().st_size > 512_000:
        parser.error("Servono un modello locale e un file di Regia entro 512 KB.")
    packet = json.loads(args.input.read_text(encoding="utf-8"))
    if packet.get("format") != "regia.br/1" or not 1 <= len(packet["sources"]) <= 68 or len(packet["apps"]) > 20:
        parser.error("Formato di ingresso non valido.")
    output = args.out or args.input.with_name(args.input.stem.removesuffix(".regia-input") + ".regia.json")
    if output.exists():
        parser.error("Il file di destinazione esiste già. Scegli un altro nome con --out.")
    system = (Path(__file__).resolve().parents[1] / "internal/ai/brief.txt").read_text(encoding="utf-8")
    fields = {k: packet[k] for k in ("sources", "apps")}
    payload = json.dumps(fields, ensure_ascii=False, separators=(",", ":"))
    start = time.monotonic()
    from mlx_lm import load, stream_generate
    model, tokenizer = load(str(args.model.resolve()))
    prompt = tokenizer.apply_chat_template(
        [{"role": "system", "content": system}, {"role": "user", "content": payload}],
        tokenize=False, add_generation_prompt=True,
    )
    if len(tokenizer.encode(prompt)) > 16384:
        parser.error("Troppi token in ingresso. Riduci il testo.")
    print("Generazione locale in corso…", flush=True)
    chunks = []
    for part in stream_generate(model, tokenizer, prompt=prompt, max_tokens=3400):
        chunks.append(part.text)
    raw = "".join(chunks).strip()
    try:
        answer = json.loads(raw.removeprefix("```json").removeprefix("```").removesuffix("```"))
    except ValueError:
        parser.error("Risposta incompleta o non strutturata. Riprova con un testo più breve.")
    if not isinstance(answer, dict) or not answer.get("title"):
        parser.error("Risposta priva di titolo.")
    usage = {"input": part.prompt_tokens, "output": part.generation_tokens,
             "ms": round((time.monotonic() - start) * 1000)}
    result = {"packet": packet, "answer": answer, "usage": usage}
    os.umask(0o077)
    with output.open("x", encoding="utf-8") as f:
        json.dump(result, f, ensure_ascii=False)
    print(f"{output} · {usage}")


if __name__ == "__main__":
    main()
