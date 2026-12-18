#!/usr/bin/env python3
"""Dati sintetici per «Assicurazioni Prova SPA». Senza --apply legge soltanto; con --offline non si collega a nulla.

Vedi scripts/README.md per l'uso e per l'elenco di ciò che crea.
"""
import os
import sys

sys.dont_write_bytecode = True  # lo script sta nel repository: niente cartelle di cache

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "seed_insurance"))

from runner import main  # noqa: E402

if __name__ == "__main__":
    main()
