# TS Test Runner

- Author: [Richard McQuiston](mailto:richard.mcquiston@gmail.com)
- Website: https://richardmcquiston.com/

[![ko-fi](https://ko-fi.com/img/githubbutton_sm.svg)](https://ko-fi.com/P1V529Z7ZP)

## Table of Contents

| [Overview](#overview) | [Getting Started](#getting-started) | [Options](#options) | [Environment Variables](#environment-variables) | [More Information](#more-information) | [Buy Me a Coffee](#buy-me-a-coffee) | [License](#license) | [Copyright](#copyright) |

## Overview

TS Test Runner (`tstest`) is a small Windows command line program. It runs one test file with Bun, npm, or Vitest. It saves everything the test prints to a text file. You can then paste that file into Claude to help debug a failing test.

It lists the test files in your `test` folder, newest first. You pick one by number or by name. It can also add a "TS Test Runner" entry to the Windows right-click menu, install a testing framework, and set environment variables for a test run.

[Back to Top](#table-of-contents)

## Getting Started

### Prerequisites

- Windows 10 or 11 for the install step and the right-click menu.
- [Bun](https://bun.sh) to use the Bun runner.
- Node.js and npm to use the npm or Vite runners. The Vite runner runs `npx vitest`.
- Go 1.24 or newer, only if you want to build the program yourself.
- Python 3, only if you want to change the program icon.

### Installation

1. Build the program. Run the build script from the repository root. In PowerShell:

   ```powershell
   .\build.ps1
   ```

   In Bash (Git Bash, Linux, or macOS):

   ```bash
   ./build.sh
   ```

   Both scripts write `dist/tstest.exe`. They always build for Windows. To build by hand, run:

   ```bash
   go build -o dist/tstest.exe ./src
   ```

2. Run the installer once:

   ```bash
   dist\tstest.exe install
   ```

   This copies the program to `%LOCALAPPDATA%\tstest`, adds that folder to your user PATH, and adds the right-click menu for `.ts`, `.tsx`, `.mts`, and `.js` files.

3. Open a new terminal. Run `tstest help` to check that it works.

To remove everything, run `tstest uninstall`. After you rebuild the program, run the installer again to update the installed copy.

The build includes the program icon from `src/rsrc_windows_amd64.syso`. To change the icon, edit `assets/tstest.ico`, run the command below, and rebuild:

```bash
python tools/make_syso.py assets/tstest.ico src/rsrc_windows_amd64.syso
```

### Usage

Run `tstest` with no arguments from a project folder. If a `test` folder exists, the program lists up to 10 test files, numbered from 0, newest first. A line with `...` means more files exist. If you run it from a `scripts` folder, it looks in `../test` instead.

```text
0. google-sheets-live.test.ts
1. auth.test.ts
...
Test file (number or filename):
Timeout in ms (blank for none):
Output file [out.txt]:
```

You can also give everything on one line:

```text
tstest [options] [number | filename]
```

| Option            | Meaning                                                       |
| ----------------- | ------------------------------------------------------------- |
| `-r`, `--runner`  | `bun` (default), `npm`, or `vite`                             |
| `-t`, `--timeout` | Timeout in milliseconds. Left out when you do not set it      |
| `-o`, `--out`     | Output file. The default is `out.txt`                         |
| `--pause`         | Wait for Enter before closing. The right-click menu uses this |
| `--install`       | Install a testing framework, then exit (see Examples)         |
| `--no-gitignore`  | Do not add the output file to `.gitignore` on this run        |
| `--env-file`      | Load `KEY=VALUE` lines from a `.env` file for this run        |
| `--env`           | Set one `KEY=VALUE` for this run. Repeat for more             |
| `--ask-env`       | Show the environment window on this run                       |
| `--no-env`        | Ignore the environment settings on this run                   |

The program runs the test from the folder that holds `package.json`. If the project has both a `.git` folder and a `.gitignore` file, it adds the output file to `.gitignore` once. You can turn this off in Options or with `--no-gitignore`.

To use the right-click menu, right-click a test file and choose **TS Test Runner**. Pick **Bun Test**, **NPM Test**, **Vite Test**, or **Options...**. On Windows 11, choose **Show more options** first.

### Examples

Run the newest test file with a ten minute timeout:

```text
tstest 0 --timeout 600000
```

This runs `bun test --timeout 600000 ./test/google-sheets-live.test.ts` and saves the output to `out.txt`.

Run a file by name and pick the output file:

```text
tstest google-sheets-live.test.ts -o google-sheets-result.txt
```

Run a file with Vitest:

```text
tstest --runner vite auth.test.ts
```

The npm runner runs `npm test -- <file>`. It does not support a timeout, so the program prints a note and skips it.

Install a testing framework in the current project:

```text
tstest --install vitest
```

This runs `npm install --save-dev vitest` in the folder that holds `package.json`. The choices are `vitest`, `jest`, `cypress`, `playwright`, and `mocha`. If the project has a `bun.lock`, `pnpm-lock.yaml`, or `yarn.lock` file, the program uses that tool instead of npm. If the framework is already in `package.json`, nothing is installed. The `--install` option only installs. The program can run tests with Bun, npm, and Vitest today. Runners for the other frameworks are on the [roadmap](./ROADMAP.md).

[Back to Top](#table-of-contents)

## Options

Run `tstest config` or choose **Options...** in the right-click menu. You can change:

- The default output file name.
- Where the output file goes: the project folder, the test file's folder, or a folder you choose.
- A default timeout.
- Install a testing framework in your project (option 5).
- Whether the output file is added to `.gitignore` (option 6). It is on by default.
- How environment variables are handled (option 7): `off`, `auto`, or `ask`.

The settings are saved in `%APPDATA%\tstest\config.json`.

[Back to Top](#table-of-contents)

## Environment Variables

Some tests need settings such as Application Programming Interface (API) keys or file paths. The program can set them for one test run. This works like running `set KEY=VALUE` in Command Prompt before the test, but the values stay inside the test process. They are not saved, printed, or written to the output file. Only the names are shown.

There are three ways to give variables:

1. **Flags.** For example:

   ```text
   tstest 0 --env-file .env --env GOOGLE_APPLICATION_CREDENTIALS=C:\keys\service.json
   ```

2. **Auto.** In Options, set option 7 to `auto`. The program loads the `.env` file in your project folder before every run.
3. **Window.** In Options, set option 7 to `ask`, or add `--ask-env`. A window opens before the run. Use **Browse** to pick a `.env` file, type extra `KEY=VALUE` lines, or do both. Typed lines win over the file. **Cancel** stops the run. If the window cannot open, the program asks in the console instead.

The right-click menu follows the Options setting.

A `.env` file has one `KEY=VALUE` per line. Blank lines and lines that start with `#` are skipped. An `export ` prefix and quotes around a value are allowed. A bad line is skipped with a warning. Keep `.env` files out of Git.

[Back to Top](#table-of-contents)

## More Information

- [Roadmap](./ROADMAP.md) lists planned features.
- [Changelog](./CHANGELOG.md) lists what changed in each release.

[Back to Top](#table-of-contents)

## Buy Me a Coffee

If this app, code, or repository has helped you or someone you know, please consider donating. I appreciate any help to offset the costs of development and/or AI Credits.

[![ko-fi](https://ko-fi.com/img/githubbutton_sm.svg)](https://ko-fi.com/P1V529Z7ZP)

[Back to Top](#table-of-contents)

## License

Apache 2

[Back to Top](#table-of-contents)

## Copyright

(c)2026 Richard McQuiston. All rights reserved.

[Back to Top](#table-of-contents)
