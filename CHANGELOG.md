# Changelog

[Back to README](./README.md)

| [Unreleased](#unreleased) | [1.0.0 - 2026-11-08](#100---2026-11-08) |

## Unreleased

### Added

- `build.sh` and `build.ps1` in the repository root. Each builds `dist/tstest.exe` for Windows.

### Changed

- The Go source files and `rsrc_windows_amd64.syso` moved into the `src` folder. Build with `go build -o dist/tstest.exe ./src`.

[Back to Top](#changelog)

---

## 1.0.0 - 2026-11-08

First release.

### Added

- Run one test file with Bun, npm, or Vitest and save everything it prints to a text file. The default file is `out.txt`.
- Optional timeout. It is only passed to the runner when you set it.
- A test file picker. It lists the `test` folder, newest first, numbered from 0, up to 10 files. A `...` line means more files exist. Run from a `scripts` folder, it looks in `../test`. Pick a file by number or by name.
- The output file is added to `.gitignore` when the project has both `.git` and `.gitignore`. This can be turned off in Options or with `--no-gitignore`.
- `tstest install` and `tstest uninstall` add or remove the program on your user PATH and in the right-click menu for `.ts`, `.tsx`, `.mts`, and `.js` files. The menu has Bun Test, NPM Test, Vite Test, and Options.
- `tstest config` opens the Options menu: default output file name, output folder, default timeout, the `.gitignore` switch, environment variable mode, and framework install.
- `--install` adds a testing framework as a dev dependency: Vitest, Jest, Cypress, Playwright, or Mocha. It uses the package manager that matches the project's lock file, and npm if there is none. It skips a framework that is already in `package.json`.
- Environment variables for a test run, from `--env-file`, `--env KEY=VALUE`, the project's `.env` file (auto mode), or a window (ask mode). Values are never printed, saved, or written to the output file.
- An application icon.

### Notes

- The npm runner does not support a timeout. The program prints a note and skips it.
- Jest, Cypress, Playwright, and Mocha can be installed, but they cannot be run by this program yet. See the [roadmap](./ROADMAP.md).

[Back to Top](#changelog)

---

[Back to README](./README.md)
