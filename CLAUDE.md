# go-midi-keyboard: working cheaply

- Verify with `make go-binaries-build`. While iterating, test only the package you changed: `go test ./via`.
- Firmware: `make firmware-logic-test` takes under a second; use it while iterating and run
  `make firmware-binary-build` once at the end.
- Firmware builds need Arm's GNU toolchain first on PATH (README, BUILD ENVIRONMENT). Homebrew's
  `arm-none-eabi-gcc` has no C library and the build fails partway.
- The tree is small: read the files directly. Start parallel subagents only when asked to, and one
  batch at a time: they share a single usage quota.
- Never flash or write to the pad unless asked.
