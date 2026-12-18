# Contributing to Regia

Thank you for your interest in Regia.

## Issues are welcome

- **Bugs:** open an [issue](https://github.com/ivseb/regia/issues/new/choose) with the version (`regia version` or the image tag), what you did, what you expected and what happened. Logs and screenshots help; remove secrets and personal data first.
- **Ideas and feature requests:** open an issue describing the problem you want to solve and who has it. A concrete example is worth more than a proposed solution.
- **Questions:** check the [documentation](https://ivseb.github.io/regia/documentazione/) first; then ask in an issue.

Issues can be written in English or Italian.

## Code contributions

For now the repository **does not accept external code contributions** (pull requests). The code has a single copyright holder, which keeps the licensing options open (the reason is explained in [docs/license.md](docs/license.md)). If you have a fix, describe it in an issue: it will be implemented and credited there.

## Large files (Git LFS)

Videos and images of the hands-on guides (`docs/guide/**/*.mp4`, `*.webm`, `*.jpg`, `*.jpeg`, `*.png`, `*.gif`, `*.webp`) are stored with [Git LFS](https://git-lfs.com), as set in `.gitattributes`. Whoever works with the guides installs it once (`git lfs install`) before cloning or committing; without it a clone gets small text pointers instead of the media.

- **New or regenerated files** go to LFS automatically when committed. Check with `git lfs ls-files` that your file is listed before pushing; if it is not, LFS is not installed and the full file would end up in the repository history.
- **Files already in the repository** (the current videos and images) are regular Git objects: history has not been rewritten and they have not been converted. They become LFS objects only when a new commit replaces them. Do not run `git lfs migrate` on shared branches: it rewrites history.
- **Other large binaries** (anything over about 1 MB that is not source) are not added to the repository; if one is needed, add its pattern to `.gitattributes` in the same commit.
- **Automation:** a workflow that needs the media checks out with `lfs: true` (see `.github/workflows/pages.yml`). Every download counts against the GitHub LFS bandwidth quota, so do not add it to workflows that do not need the files.

## Security

Do not open public issues for vulnerabilities: see [SECURITY.md](SECURITY.md).

---

**Italiano.** Segnalazioni e idee sono benvenute nelle issue, in italiano o in inglese. Per ora il repository non accetta contributi di codice esterni (pull request): il motivo è in [docs/license.md](docs/license.md). Le vulnerabilità non vanno nelle issue pubbliche: vedi [SECURITY.md](SECURITY.md). Video e immagini delle guide (`docs/guide`) stanno in Git LFS (`.gitattributes`): installa `git lfs install` prima di clonare o committare; i file nuovi o rigenerati vanno su LFS da soli, quelli già nel repository restano com'erano e la storia non si riscrive (vedi la sezione «Large files (Git LFS)» sopra).
