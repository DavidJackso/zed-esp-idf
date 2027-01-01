# ESP-IDF Tools for Zed

Use Espressif clangd for C and C++ on Linux or WSL2. Accepting a completion can insert the public SDK header or `sdkconfig.h`. The server also shows numeric `CONFIG_*` values and menu paths when the build supplies them. The separate ESP-IDF Snippets extension is optional.

## Install from source

1. Install Rust via rustup on the computer running the Zed client. Run `rustup target add wasm32-wasip2`. On Windows, build the extension on Windows and open the firmware folder with Zed's WSL support.
2. In Zed 1.33, run **zed: install dev extension** and select the directory containing this README, `extensions/esp-idf-tools`. Selecting the repository root installs snippets instead.
3. In the Linux or WSL environment, install ESP-IDF, the GCC toolchain for your target, `esp-clangd` and `esp-clang-libs`. See the [installation guide](../../README.md#installation).
4. With the [v0.2.0 CLI](https://github.com/DavidJackso/zed-esp-idf/releases/tag/v0.2.0) on PATH, run the following in a trusted firmware project that includes ESP-IDF's `project.cmake`.

```sh
espctl version
espctl setup --print
espctl setup
espctl check
```

Open the project root in Zed, review the project settings and trust the folder. Reopen an existing workspace to pick up server changes. Try completing `esp_timer_get_t` in a C file or `CONFIG_FREERTOS_H` in a preprocessor condition. Use **dev: open language server logs** to inspect `esp-idf-lsp`.

## How activation works

`setup` enables the extension only in this project, disables the built-in clangd there, and configures the GCC flag filter. If build metadata is missing, it runs `idf.py reconfigure`. The preview prints the two files without invoking the SDK. With custom settings, manually merge the preview into your existing files. An exact matching legacy CLI configuration can be upgraded automatically. Keep `espctl zed-tasks` as a separate optional step for terminal tasks.

If the project already contains the settings and a configured build, the extension can run without a CLI on PATH. It looks for `espctl 0.2.0` outside the project, then verifies a private cached copy or downloads the matching Linux x86_64 or ARM64 binary from GitHub Releases. The expected SHA-256 values ship in the extension. The private copy is only available to the language server. Shell commands and Zed tasks still require a CLI on PATH.

To opt in manually, merge these settings into `.zed/settings.json`, merge the [clangd filter](../../cli/cmd/espctl/clangd.yaml) into `.clangd` and run `idf.py reconfigure` in an activated ESP-IDF terminal.

```json
{
  "languages": {
    "C": { "language_servers": ["esp-idf-lsp", "!clangd", "..."] },
    "C++": { "language_servers": ["esp-idf-lsp", "!clangd", "..."] }
  }
}
```

To switch back, remove those two server selections and restore your previous settings. Ordinary C and C++ projects retain their default servers. If the SDK changes, reconfigure with the selected SDK and restart the language server.

## Development

Run `cargo test --locked` and `cargo build --locked --release --target wasm32-wasip2` here. For a release, run `scripts/build-cli.sh dist` from the repository root with Go 1.26.5. Update the CLI, Cargo and manifest versions together and copy the verified `dist/SHA256SUMS` here before building the extension and tagging the release.
