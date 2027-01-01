<p align="center"><a href="README.ru.md">Русский</a> · <strong>English</strong></p>

<h1 align="center">
  <img src="docs/assets/espctl.svg" width="88" height="88" alt=""><br>
  ESP-IDF Tools for Zed
</h1>

<p align="center">
  <a href="https://github.com/DavidJackso/zed-esp-idf/actions/workflows/ci.yml"><img src="https://github.com/DavidJackso/zed-esp-idf/actions/workflows/ci.yml/badge.svg?branch=main" alt="Go CI status"></a>
  <a href="https://github.com/DavidJackso/zed-esp-idf/releases/latest"><img src="https://img.shields.io/github/v/release/DavidJackso/zed-esp-idf?label=release&amp;color=007e73" alt="Latest release"></a>
  <a href="cli/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/DavidJackso/zed-esp-idf?filename=cli%2Fgo.mod&amp;label=Go&amp;color=007d9c" alt="Go version"></a>
</p>

<p align="center">Complete ESP-IDF calls, build C and C++ projects, and flash your board directly from Zed.</p>

<p align="center">
  <a href="docs/assets/completion.gif">
    <picture>
      <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/completion.png">
      <img src="docs/assets/completion.gif" alt="Selecting esp_timer_get_time() in Zed adds the esp_timer.h include to demo.c" width="994">
    </picture>
  </a><br>
  <em>Select <code>esp_timer_get_time()</code> and Zed adds <code>#include "esp_timer.h"</code>.</em>
</p>

- **`espctl`** finds your ESP-IDF installation, configures clangd, and runs `idf.py`. Use it from the terminal or through [20 Zed tasks](#zed-tasks-and-cli-commands).
- **[ESP-IDF Tools](extensions/esp-idf-tools)** enables SDK and `CONFIG_*` completions in selected Linux and WSL2 projects.
- **[ESP-IDF Snippets](#snippets)** adds 13 templates per language. This optional extension works without the SDK. You can build firmware and use SDK completions without installing it.

[Installation](#installation) · [First project](#first-project) · [Existing project](#existing-project) · [Flashing](#flash-and-monitor) · [Dependencies](#automatic-headers-and-dependencies) · [Troubleshooting](#troubleshooting)

[Share your setup or report a problem](https://github.com/DavidJackso/zed-esp-idf/issues/new?template=feedback.yml) · [MIT license](LICENSE)

## Installation

Use **Linux or WSL2** for the full workflow. On Windows, open your distribution with [`projects: open wsl`](https://zed.dev/docs/remote-development#wsl-support) and install Go, ESP-IDF, and `espctl` in that distribution. Native Windows and macOS support SDK diagnostics, serial port discovery, and task installation.

1. Install [Zed](https://zed.dev/), Git, and [Go 1.22 or later](https://go.dev/doc/install).
2. If you need the SDK, install [ESP-IDF Installation Manager (EIM)](https://docs.espressif.com/projects/idf-im-ui/en/latest/) and run `eim wizard`. Select the GCC toolchain for your chip. Code completion also requires `esp-clangd` and `esp-clang-libs`. A manual ESP-IDF installation works too.
3. Build `espctl` from source in the same environment that will run your tasks.

```sh
git clone https://github.com/DavidJackso/zed-esp-idf.git
cd zed-esp-idf/cli
go install ./cmd/espctl
export PATH="$(go env GOPATH)/bin:$PATH"
espctl doctor
```

Copy the `export PATH` line from the example into `~/.zshrc` or `~/.bashrc` so new terminals can find `espctl`. If you set `GOBIN`, add that directory to `PATH` instead. Run `command -v espctl` in Zed’s terminal to verify the path.

`doctor` reports the SDK and Python paths, checks the tools and Python dependencies, and lists serial ports. **You can build even if you see `Serial ports: none found`.** Connect a board when you’re ready to flash or read logs.

## ESP-IDF Tools extension

For project-specific C and C++ completions, install [ESP-IDF Tools](extensions/esp-idf-tools) in Zed 1.33. Select `extensions/esp-idf-tools` in **zed: install dev extension**. Building from source needs Rust on the Zed client. The repository root still provides the independent snippets extension.

On Linux or WSL2 you can install the [v0.2.0 CLI](https://github.com/DavidJackso/zed-esp-idf/releases/tag/v0.2.0) without Go. After installing the SDK, run the following in Bash from the root of a trusted firmware project. Use `arm64` instead of `amd64` on ARM64. Choose a different destination if you already have a custom CLI there.

```bash
arch=amd64
base=https://github.com/DavidJackso/zed-esp-idf/releases/download/v0.2.0
(
  set -e
  cd "$(mktemp -d)"
  curl -fsSLO "$base/espctl-linux-$arch"
  curl -fsSLO "$base/SHA256SUMS"
  grep "  espctl-linux-$arch$" SHA256SUMS | sha256sum -c -
  install -Dm755 "espctl-linux-$arch" "$HOME/.local/bin/espctl"
) && export PATH="$HOME/.local/bin:$PATH" && espctl version && espctl setup
```

Keep `~/.local/bin` on your PATH. Reopen the folder in Zed and run `espctl check`. Use `espctl setup --print` to preview or merge custom settings. This replaces the `espctl clangd` step below for extension users. Install tasks separately with `espctl zed-tasks`.

For a project with these settings already in place, the extension can download and verify a private CLI for the language server. Try `CONFIG_FREERTOS_H` to see the current tick rate and `esp_timer_get_t` to insert a header. [Installation, offline use and troubleshooting](extensions/esp-idf-tools/README.md).

## First project

Create a C project in a new directory. The `--zed` flag installs tasks and sets up code completion. Without it, `init` creates just the ESP-IDF project.

```sh
mkdir -p ~/esp
cd ~/esp
espctl init --zed hello_zed
cd hello_zed
```

Open the `hello_zed` directory containing the top-level `CMakeLists.txt` in Zed. If you see **!** in the title bar, review the generated settings and [trust the folder](https://zed.dev/docs/worktree-trust) to let Zed start the configured language server.

Replace the contents of `main/hello_zed.c` with this code and save the file.

```c
#include "esp_log.h"

void app_main(void)
{
    ESP_LOGI("demo", "Hello from Zed!");
}
```

In the command palette, run [`task: spawn`](https://zed.dev/docs/tasks), type `ESP-IDF`, and choose **ESP-IDF: Build**. You can also run `espctl build` from the project root. The build produces `build/hello_zed.bin` and leaves the board untouched.

For **C++**, run `espctl init --zed --cpp hello_cpp` from `~/esp`. Use `extern "C" void app_main(void)` in `main/hello_cpp.cpp`. This requires an SDK that supports [`idf.py create-project --cpp`](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/tools/idf-py.html).

If you omit the name, `init` prompts for one. Start the name with an ASCII letter or digit. Subsequent characters may also include `_` and `-`. The command creates a new directory and refuses to write into an existing one.

## Existing project

Run these commands from the firmware project root. If you already have the tasks, start with `espctl clangd`.

```sh
espctl zed-tasks
espctl clangd
espctl check
```

| Project file | Purpose |
| --- | --- |
| `.zed/tasks.json` | Commands in `task: spawn`. You can also install the [task template](cli/cmd/espctl/tasks.json) in a parent directory to create projects with **Init Project**. |
| `.zed/settings.json` | Paths to `espctl`, clangd, and the compilers on your machine. Review these before committing the file. |
| `.clangd` | Indexing settings and a filter for incompatible GCC flags. This affects the editor only. |
| `build/compile_commands.json` and `build/project_description.json` | Compiler commands and component metadata. If the compilation database is missing, `espctl clangd` runs `idf.py reconfigure`. |

If your project has custom settings, preview the files with `espctl zed-tasks --print` and `espctl clangd --print` and merge the parts you need. `zed-tasks` reports an error and keeps the existing file. `clangd` can upgrade a previous Zed settings template if its contents and SDK paths match exactly. Restart the language server in Zed after changing the settings.

## Flash and monitor

Connect the board with a USB data cable. From the project root, list the ports and identify the chip. Replace `/dev/ttyUSB0` with the path shown by `espctl ports`.

```sh
espctl ports
espctl set-port /dev/ttyUSB0
espctl detect
espctl check
```

`detect` runs [`esptool read-mac`](https://docs.espressif.com/projects/esptool/en/latest/esp32/esptool/basic-commands.html) to report the chip model and MAC address. It may reset the board. Both the firmware and the project’s build target stay unchanged.

Compare the chip model with the `target` reported by `espctl check`. If they differ, choose a target from `espctl set-target --list`. For example, use `espctl set-target esp32c3` for an ESP32-C3. [Changing the target](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/tools/idf-py.html) clears `build/` and regenerates `sdkconfig`, saving the previous file as `sdkconfig.old`.

In Zed, run `task: spawn` and type `ESP-IDF: Set`. **Set Port** saves the project’s port, and **Set Target** selects the chip to build for.

![Zed task picker showing ESP-IDF Set Port and Set Target](docs/assets/zed-tasks.png)

Once the port and target are correct, run **ESP-IDF: Flash & Monitor** or use the terminal.

```sh
espctl flash-monitor
```

This builds the firmware if needed, **writes it to the selected board**, and opens [IDF Monitor](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/tools/idf-monitor.html). For the example above, look for `demo: Hello from Zed!` in the log. Press `Ctrl+]` to exit. Close the monitor before flashing again.

- `espctl monitor` reads logs from the current firmware. The monitor resets the board on connection by default. Use `espctl monitor --no-reset` to keep it running.
- Port selection follows this order — `--port` → `ESPPORT` → saved port → only detected port. If several ports are available, choose one explicitly, for example `espctl flash --port /dev/ttyACM0`.
- `set-port` saves the path without checking the connection. If `ports` shows only a saved path, verify the connection with `espctl detect`. The preference is stored per project path, usually in `~/.config/espctl/ports/`. Run `espctl set-port --clear` to forget it.

### USB in WSL2

If Windows shows a COM port but WSL lists no devices, [install usbipd-win](https://learn.microsoft.com/en-us/windows/wsl/connect-usb) and keep a WSL terminal open. Run `usbipd list` in **PowerShell**. Replace `4-4` with the BUSID of your board.

1. If the device is marked `Not shared`, run `usbipd bind --busid 4-4` in PowerShell as administrator.
2. Run `usbipd attach --wsl --busid 4-4` in a regular PowerShell window.
3. In **WSL**, run `espctl ports` again. Use the listed `/dev/ttyUSB…` or `/dev/ttyACM…` path. You may need to repeat `attach` after reconnecting the cable.

## Automatic headers and dependencies

Zed starts `espctl lsp`, which forwards requests to clangd. If clangd leaves out an include edit, `espctl` looks for an unambiguous function declaration in the SDK’s public `esp_*.h`, `driver/*.h`, and `nvs*.h` headers. If the build metadata is missing or points to a different SDK, ordinary clangd completions still work.

To try the [demo](docs/assets/completion.gif), replace the body of `app_main` in `main/hello_zed.c` with these two lines.

```c
int64_t uptime = 0;
ESP_LOGI("demo", "Uptime: %lld us", uptime);
```

1. Give clangd time to index the SDK. Replace `0` with `esp_timer_get_t` and choose `esp_timer_get_time()` from the [completion list](https://zed.dev/docs/completions) (`Ctrl+Space`). Look for `#include "esp_timer.h"` at the top of the file.
2. Save the source file and any open `CMakeLists.txt`. Run **ESP-IDF: Check C/C++ File** from the source tab. If the compiler can already find the header, even through another component, you’re done.
3. If the check suggests adding `esp_timer`, review the list and run **ESP-IDF: Fix Dependencies**. The task adds the missing dependencies for that file to the component’s `PRIV_REQUIRES`, runs `idf.py reconfigure`, and checks the include paths again.

```sh
espctl check main/hello_zed.c
espctl check --fix main/hello_zed.c
```

| Prefix | Function | Header | Component |
| --- | --- | --- | --- |
| `esp_timer_get_t` | `esp_timer_get_time` | `esp_timer.h` | `esp_timer` |
| `esp_wifi_star` | `esp_wifi_start` | `esp_wifi.h` | `esp_wifi` |
| `gpio_set_l` | `gpio_set_level` | `driver/gpio.h` | `esp_driver_gpio` |

**When CMake changes**

- Accepting a completion edits only the open document. The separate `espctl check --fix` command checks direct, unconditional `#include` directives in the source file and skips headers already on the include path.
- Add dependencies manually if multiple components provide the header or if `idf_component_register` uses variables or appears more than once. For public headers, check [`REQUIRES`](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/build-system.html#component-requirements).
- If reconfiguration fails, `espctl` restores the previous CMake file as long as nothing else has changed it in the meantime. Resolve the error and run `espctl reconfigure`.

## Snippets

Run [`zed: install dev extension`](https://zed.dev/docs/extensions/developing-extensions) in Zed’s command palette and select the root of this repository containing [extension.toml](extension.toml). In a C or C++ file, type `esp_`, pick a snippet, and use `Tab` to move between fields.

To install a subset, run [`snippets: open folder`](https://zed.dev/docs/snippets) and copy the entries you want from [c.json](snippets/c.json) and [c++.json](snippets/c++.json). Merge entries with any existing files of the same name. Use one installation method to avoid duplicate suggestions.

| Prefix | Where to use it |
| --- | --- |
| `esp_blink` | In an empty file. A complete LED blink program with GPIO and interval fields |
| `esp_main`, `esp_headers` | At file scope. The entry point and the headers used by the other snippets |
| `esp_gpio_out`, `esp_gpio_in` | Inside a function. Set up an output with an initial level or an input with a pull resistor |
| `esp_gpio_write`, `esp_gpio_read` | Inside a function. Write or read a GPIO level |
| `esp_delay` | Inside a FreeRTOS task. Delay in milliseconds |
| `esp_task`, `esp_task_start` | Define a task function before `app_main` and start it inside `app_main` |
| `esp_logi`, `esp_loge` | Inside a function. Log an info or error message |
| `esp_check` | Inside a function. Check a return value with `ESP_ERROR_CHECK` |

For `esp_blink`, replace the contents of the generated source file so there’s only one `app_main`. The defaults are GPIO 2 and a 500 ms interval. Check your board’s schematic for the LED pin. This example assumes a simple LED controlled by a GPIO level.

## Zed tasks and CLI commands

Run `task: spawn` in your firmware project. In the table, `FILE` is the path to a saved source file. Zed supplies it from the active tab. Run `espctl --help` for the command list or use a command’s own help, such as `espctl monitor --help`.

| Zed task | Terminal command | Action |
| --- | --- | --- |
| ESP-IDF: Doctor | `espctl doctor` | Check the SDK, Python, and serial ports |
| ESP-IDF: Init Project | `espctl init --zed` | Create a C project |
| ESP-IDF: Init C++ Project | `espctl init --zed --cpp` | Create a C++ project |
| ESP-IDF: Configure C/C++ (clangd) | `espctl clangd` | Set up completions and go to definition |
| ESP-IDF: Check C/C++ File | `espctl check FILE` | Check settings and source file dependencies |
| ESP-IDF: Fix Dependencies | `espctl check --fix FILE` | Update component dependencies and reconfigure |
| ESP-IDF: Ports | `espctl ports` | List ports and the saved selection |
| ESP-IDF: Set Port | `espctl set-port` | Choose a port for this project |
| ESP-IDF: Detect Chip | `espctl detect` | Read the chip model and MAC address |
| ESP-IDF: Set Target | `espctl set-target` | Choose the build target |
| ESP-IDF: Menuconfig | `espctl menuconfig` | Open the firmware configuration menu |
| ESP-IDF: Reconfigure | `espctl reconfigure` | Regenerate CMake files and the compilation database |
| ESP-IDF: Build | `espctl build` | Build the firmware |
| ESP-IDF: Size | `espctl size` | Show memory usage |
| ESP-IDF: Flash | `espctl flash` | Build if needed and flash the board |
| ESP-IDF: Monitor | `espctl monitor` | Open the serial monitor |
| ESP-IDF: Flash & Monitor | `espctl flash-monitor` | Flash the board and open the monitor |
| ESP-IDF: Clean | `espctl clean` | Remove compiled files |
| ESP-IDF: Full Clean | `espctl fullclean` | Clear the entire build directory |
| ESP-IDF: Erase Flash | `espctl erase-flash` | Erase all flash data on the board |

**Check the project and port before confirming.** `fullclean` and `erase-flash` prompt for confirmation. `set-target` prompts when `build/` or `sdkconfig` exists. The CLI accepts `--yes` to skip the prompt. Zed tasks keep these prompts enabled.

## Troubleshooting

Run `espctl doctor` to check your installation. Within a project, `espctl check` checks the SDK, clangd settings, and compilation database. It also reports the number of cached index files. Use `espctl check FILE` to check the dependencies of a saved source file as well. If `check` returns exit code 1, review the output before editing files.

| Symptom | What to check |
| --- | --- |
| `espctl: command not found` in Zed | Run `command -v espctl` in Zed’s terminal. Check `PATH`, `go env GOBIN GOPATH`, and the selected WSL distribution. |
| Only **Doctor** appears in the task list | This repository’s [local task](.zed/tasks.json) uses `go run`. Open the firmware project root and install the tasks with `espctl zed-tasks`. |
| Tasks appear twice | Compare `zed: open tasks` and `zed: open project tasks`. Keep one copy of each task, either globally or in the project. |
| `doctor` reports an unsupported Python version | Check the `ESP-IDF` and `Python` paths at the top of the output. Activate the matching SDK environment. If the virtual environment’s interpreter is missing, repair the installation with EIM. |
| `Serial ports: none found` | Check the cable and [USB attachment in WSL](#usb-in-wsl2). On Linux, `espctl ports` looks for `/dev/ttyUSB*` and `/dev/ttyACM*`. |
| `Permission denied` or a busy port | Close other serial monitors. Compare the device group (`ls -l /dev/ttyUSB0`) with your user’s groups (`id`). |
| `init --zed` created the project but completions are missing | Check folder trust, `esp-clangd`, `esp-clang-libs`, and the GCC toolchain for your chip. Run `espctl clangd` in the new directory and restart the language server. |
| Completions only show symbols from the project | Compare `.zed/settings.json` with `espctl clangd --print`. Check for `--compile-commands-dir=build` in `lsp.clangd.binary.arguments` so clangd can index SDK sources. |
| `outside the build` or `missing compile command` | Add the file to the component’s `SRCS`, run `espctl reconfigure`, then repeat `espctl check FILE`. |
| Undefined `digitalWrite`, `pinMode`, or `HIGH` | In a standard ESP-IDF project, use `app_main`, `gpio_set_direction`, `gpio_set_level`, and `vTaskDelay`. See `esp_blink` for a complete example. |

### SDK selection

`espctl` checks the absolute `IDF_PATH` first, then the EIM registry, `idf.py` on `PATH`, and finally `~/esp/esp-idf` and `~/esp-idf`. An invalid `IDF_PATH` stops the search. If you have several installations, choose one with `eim select` and make sure `IDF_PATH` isn’t pointing to a different version.

- On Linux and WSL the default EIM registry is `~/.espressif/tools/eim_idf.json`. To use another location, set `ESPCTL_EIM_CONFIG` to the absolute file path. Build commands read the environment from the registered EIM activation script.
- Manual installations respect `IDF_TOOLS_PATH` and `IDF_PYTHON_ENV_PATH`. Build commands use the active environment or the selected SDK’s `export.sh`.
- `doctor` runs `idf_tools.py check` and `idf_tools.py check-python-dependencies`. Both `espctl ports` and `espctl zed-tasks` work without an SDK.

## Development

The CLI lives in [cli/cmd/espctl](cli/cmd/espctl) and the C and C++ templates in [snippets](snippets). The [design notes on headers and dependencies](docs/next-stage.md) are in Russian and link to the relevant tests.

From the repository root, run the same checks as [GitHub Actions](.github/workflows/ci.yml). These only need Go.

```sh
cd cli
go test ./...
go vet ./...
```

For integration tests, stay in `cli/`. You’ll need Linux or WSL2, ESP-IDF with the C++ template, the clangd tools, and a compiler for the default target. No board is required.

```sh
ESPCTL_TEST_SDK=1 go test -count=1 -timeout 10m -run '^(TestClangdCompletions|TestSnippetFirmware)$' -v ./...
```

The tests create temporary projects, verify C and C++ completions and header insertion, run `--fix` twice to check for duplicate edits, and build firmware from snippets. The build examples in this README were tested on Ubuntu 22.04 under WSL2 with ESP-IDF v6.2-beta1 targeting `esp32`.

When reporting a bug, include your OS, ESP-IDF version, chip model, and the command that reproduces it. Remove personal paths and device identifiers from logs before posting.
