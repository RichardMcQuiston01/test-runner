# Roadmap

[Back to README](./README.md)

| [Status](#status) | [Run More Frameworks](#run-more-frameworks) | [Support More Languages](#support-more-languages) | [Planned Runners](#planned-runners) | [Known Differences](#known-differences) |

## Status

**Everything below is planned. None of it is built yet.** Today the tool runs TypeScript and JavaScript tests with Bun, npm, or Vitest.

[Back to Top](#roadmap)

## Run More Frameworks

The program can already install Jest, Cypress, Playwright, and Mocha with `--install`. It cannot run them yet. The plan is to add a runner for each one, so the right-click menu and `--runner` work with every installed framework.

[Back to Top](#roadmap)

## Support More Languages

The picker, the output file, the `.gitignore` update, and the exit code already work for any language. These changes would remove the TypeScript-only parts:

1. **Runner definitions in a config file.** Each runner gets a command template, a timeout flag, the file name patterns it matches, and the files that mark a project root. You could add your own runner without rebuilding the program.
2. **Pick the runner automatically.** The program looks for `go.mod`, `pyproject.toml`, `package.json`, and similar files. It then uses the matching runner when you do not pass `--runner`.
3. **Right-click menu for each file type.** A `.py` file would show only the Python runners. A `.go` file would show only the Go runners.
4. **More test folders.** Look in `test`, `tests`, and `__tests__`, not just `test`.
5. **A new name.** "TS Test Runner" no longer fits once other languages work, so the program and the menu entry would be renamed.

[Back to Top](#roadmap)

## Planned Runners

Python and Go come first. The others follow.

| Language | Runner               | Test files                | Project root file           |
| -------- | -------------------- | ------------------------- | --------------------------- |
| Python   | `pytest`             | `test_*.py`, `*_test.py`  | `pyproject.toml`            |
| Go       | `go test`            | `*_test.go`               | `go.mod`                    |
| Rust     | `cargo test`         | `tests/*.rs`              | `Cargo.toml`                |
| C#       | `dotnet test`        | `*Tests.cs`               | `*.csproj`                  |
| Java     | `mvn test`           | `*Test.java`              | `pom.xml`                   |

[Back to Top](#roadmap)

## Known Differences

- **Go and Rust test packages, not single files.** The picker would still list files. The program would run the package that holds the file, and narrow the run to one test when it can.
- **Timeout flags differ.** Go uses `-timeout`. `pytest` needs a plugin for `--timeout`. Cargo has no timeout flag. Each runner would say which flag it uses. When there is none, the program prints a note and skips the timeout, as it does for npm today.

[Back to Top](#roadmap)

---

[Back to README](./README.md)
