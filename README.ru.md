<p align="center"><strong>Русский</strong> · <a href="README.md">English</a></p>

<h1 align="center">
  <img src="docs/assets/espctl.svg" width="88" height="88" alt=""><br>
  ESP-IDF Tools for Zed
</h1>

<p align="center">
  <a href="https://github.com/DavidJackso/zed-esp-idf/actions/workflows/ci.yml"><img src="https://github.com/DavidJackso/zed-esp-idf/actions/workflows/ci.yml/badge.svg?branch=main" alt="Статус проверок Go"></a>
  <a href="https://github.com/DavidJackso/zed-esp-idf/releases/latest"><img src="https://img.shields.io/github/v/release/DavidJackso/zed-esp-idf?label=release&amp;color=007e73" alt="Последний релиз"></a>
  <a href="cli/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/DavidJackso/zed-esp-idf?filename=cli%2Fgo.mod&amp;label=Go&amp;color=007d9c" alt="Версия Go"></a>
</p>

<p align="center">Автодополнение ESP-IDF, сборка и прошивка проектов на C и C++ прямо из Zed.</p>

<p align="center">
  <a href="docs/assets/completion.gif">
    <picture>
      <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/completion.png">
      <img src="docs/assets/completion.gif" alt="В Zed выбор esp_timer_get_time() добавляет в demo.c заголовок esp_timer.h" width="994">
    </picture>
  </a><br>
  <em>Выберите <code>esp_timer_get_time()</code>, и Zed добавит <code>#include "esp_timer.h"</code>.</em>
</p>

- **`espctl`** находит установленный ESP-IDF, настраивает clangd и запускает `idf.py`. Работайте в терминале или через [20 задач Zed](#команды-и-задачи-zed).
- **[ESP-IDF Tools](extensions/esp-idf-tools)** включает подсказки SDK и `CONFIG_*` в выбранных проектах Linux и WSL2.
- **[ESP-IDF Snippets](#сниппеты)** добавляет 13 шаблонов для каждого языка. Расширение ставится отдельно и работает без SDK. Для автодополнения и сборки оно необязательно.

[Установка](#установка) · [Первый проект](#первый-проект) · [Существующий проект](#существующий-проект) · [Прошивка](#прошивка-и-монитор) · [Зависимости](#автоматические-заголовки-и-зависимости) · [Диагностика](#диагностика)

[Рассказать о своём опыте или сообщить об ошибке](https://github.com/DavidJackso/zed-esp-idf/issues/new?template=feedback.yml) · [Лицензия MIT](LICENSE)

## Установка

Для полного набора команд используйте **Linux или WSL2**. В Windows откройте дистрибутив через [`projects: open wsl`](https://zed.dev/docs/remote-development#wsl-support) и установите Go, ESP-IDF и `espctl` в нём же. В macOS и Windows без WSL доступны диагностика SDK, список портов и установка задач.

1. Установите [Zed](https://zed.dev/), Git и [Go 1.22 или новее](https://go.dev/doc/install).
2. Если SDK ещё нет, установите [ESP-IDF Installation Manager (EIM)](https://docs.espressif.com/projects/idf-im-ui/en/latest/) и запустите `eim wizard`. Выберите компилятор GCC для своего чипа. Для подсказок также нужны `esp-clangd` и `esp-clang-libs`. Подходит и установленная вручную копия ESP-IDF.
3. Соберите `espctl` из исходников в терминале той среды, где будут выполняться задачи.

```sh
git clone https://github.com/DavidJackso/zed-esp-idf.git
cd zed-esp-idf/cli
go install ./cmd/espctl
export PATH="$(go env GOPATH)/bin:$PATH"
espctl doctor
```

Чтобы `espctl` был доступен в новых терминалах, скопируйте строку с `export PATH` из примера в `~/.zshrc` или `~/.bashrc`. Если задан `GOBIN`, добавьте в `PATH` этот каталог. Проверьте результат командой `command -v espctl` в терминале Zed.

`doctor` выводит путь к SDK и интерпретатору Python, проверяет инструменты и зависимости, затем ищет последовательные порты. **`Serial ports: none found` не мешает сборке.** Плата понадобится при прошивке и чтении логов.

## Расширение ESP-IDF Tools

Для подсказок C и C++ в конкретном проекте установите [ESP-IDF Tools](extensions/esp-idf-tools) в Zed 1.33. В команде **zed: install dev extension** выберите папку `extensions/esp-idf-tools`. Для сборки из исходников нужен Rust на машине с клиентом Zed. Корень репозитория по-прежнему устанавливает отдельное расширение со сниппетами.

В Linux и WSL2 можно установить [CLI v0.2.0](https://github.com/DavidJackso/zed-esp-idf/releases/tag/v0.2.0) без Go. После установки SDK выполните команды в Bash из корня доверенного проекта прошивки. Для ARM64 замените `amd64` на `arm64`. Если уже установили собственную сборку CLI в тот же каталог, выберите другой путь.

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

Добавьте `~/.local/bin` в PATH для новых терминалов. Переоткройте папку в Zed и выполните `espctl check`. Команда `espctl setup --print` показывает настройки для ручного объединения. При работе с расширением используйте `espctl setup` вместо шага `espctl clangd` ниже. Задачи устанавливаются отдельно командой `espctl zed-tasks`.

В уже настроенном проекте расширение может само скачать и проверить копию CLI для языкового сервера. Наберите `CONFIG_FREERTOS_H` для просмотра частоты тиков или `esp_timer_get_t` для вставки заголовка. [Установка и диагностика на английском](extensions/esp-idf-tools/README.md).

## Первый проект

Создайте проект на C в отдельной папке. Флаг `--zed` устанавливает задачи и настраивает подсказки. Без него `init` создаёт только проект ESP-IDF.

```sh
mkdir -p ~/esp
cd ~/esp
espctl init --zed hello_zed
cd hello_zed
```

Откройте в Zed папку `hello_zed` с корневым `CMakeLists.txt`. Если в заголовке окна есть значок **!**, проверьте настройки созданного проекта и [подтвердите доверие к папке](https://zed.dev/docs/worktree-trust), чтобы Zed запустил настроенный языковой сервер.

Замените содержимое `main/hello_zed.c` этим кодом и сохраните файл.

```c
#include "esp_log.h"

void app_main(void)
{
    ESP_LOGI("demo", "Hello from Zed!");
}
```

В палитре команд Zed выберите [`task: spawn`](https://zed.dev/docs/tasks), введите `ESP-IDF` и запустите **ESP-IDF: Build**. В терминале из корня проекта та же сборка запускается командой `espctl build`. Результат — `build/hello_zed.bin`. **Build** оставляет содержимое платы без изменений.

Для **C++** выполните `espctl init --zed --cpp hello_cpp` из `~/esp`. В `main/hello_cpp.cpp` используйте `extern "C" void app_main(void)`. Для этого варианта нужна версия SDK с поддержкой [`idf.py create-project --cpp`](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/tools/idf-py.html).

Если опустить имя, `init` запросит его. Используйте латинские буквы, цифры, `_` и `-`. Первый символ должен быть буквой или цифрой. Если каталог уже существует, команда завершится без изменений.

## Существующий проект

Выполните команды в корне проекта прошивки. Если задачи уже установлены, начните с `espctl clangd`.

```sh
espctl zed-tasks
espctl clangd
espctl check
```

| Файл проекта | Назначение |
| --- | --- |
| `.zed/tasks.json` | Команды в меню `task: spawn`. [Шаблон задач](cli/cmd/espctl/tasks.json) можно установить и в родительскую папку, чтобы создавать проекты через **Init Project**. |
| `.zed/settings.json` | Пути к `espctl`, clangd и компиляторам на этом компьютере. Проверьте их перед добавлением файла в Git. |
| `.clangd` | Настройки индексации и фильтр несовместимых флагов GCC для редактора. Команды сборки остаются прежними. |
| `build/compile_commands.json` и `build/project_description.json` | Команды компиляции и сведения о компонентах. Если базы компиляции ещё нет, `espctl clangd` запускает `idf.py reconfigure`. |

Если у проекта уже есть свои настройки, выведите предлагаемые файлы через `espctl zed-tasks --print` и `espctl clangd --print` и перенесите нужные части вручную. `zed-tasks` сохраняет существующий файл и сообщает об ошибке. `clangd` может обновить старый шаблон настроек Zed при полном совпадении текста и путей SDK. После изменения настроек перезапустите языковой сервер в Zed.

## Прошивка и монитор

Подключите плату USB-кабелем с передачей данных. В корне проекта найдите порт и определите чип. Вместо `/dev/ttyUSB0` подставьте путь из вывода `espctl ports`.

```sh
espctl ports
espctl set-port /dev/ttyUSB0
espctl detect
espctl check
```

`detect` вызывает [`esptool read-mac`](https://docs.espressif.com/projects/esptool/en/latest/esp32/esptool/basic-commands.html) и показывает модель чипа и MAC-адрес. Плата может перезагрузиться. Команда оставляет прошивку и цель сборки без изменений.

Сравните модель чипа со значением `target` в выводе `espctl check`. Если они различаются, выберите цель из `espctl set-target --list`. Например, для ESP32-C3 выполните `espctl set-target esp32c3`. При [смене цели](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/tools/idf-py.html) ESP-IDF очищает `build/` и пересоздаёт `sdkconfig`, сохраняя прежний файл как `sdkconfig.old`.

В Zed откройте `task: spawn` и введите `ESP-IDF: Set`. Задача **Set Port** запоминает порт проекта, а **Set Target** выбирает чип для сборки.

![Меню задач Zed с командами ESP-IDF Set Port и Set Target](docs/assets/zed-tasks.png)

Когда порт и цель выбраны, запустите **ESP-IDF: Flash & Monitor** или выполните в терминале следующую команду.

```sh
espctl flash-monitor
```

Команда при необходимости соберёт прошивку, **запишет её на выбранную плату** и откроет [IDF Monitor](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/tools/idf-monitor.html). Для примера выше найдите в логе `demo: Hello from Zed!`. Выход — `Ctrl+]`. Закройте монитор перед следующей прошивкой.

- `espctl monitor` открывает логи уже прошитой платы. По умолчанию монитор сбрасывает плату при подключении. Для чтения без сброса используйте `espctl monitor --no-reset`.
- Приоритет выбора порта — `--port` → `ESPPORT` → сохранённый порт → единственный обнаруженный порт. Если кандидатов несколько, укажите один явно, например `espctl flash --port /dev/ttyACM0`.
- `set-port` сохраняет путь без проверки подключения. Если `ports` показывает только сохранённый путь, проверьте подключение через `espctl detect`. Выбор хранится отдельно для каждого проекта, обычно в `~/.config/espctl/ports/`. Сбросить его можно через `espctl set-port --clear`.

### USB в WSL2

Если Windows видит COM-порт, а в WSL список пуст, [установите usbipd-win](https://learn.microsoft.com/en-us/windows/wsl/connect-usb) и оставьте терминал WSL открытым. В **PowerShell** выполните `usbipd list`. Замените `4-4` на BUSID своей платы.

1. Если рядом с устройством указано `Not shared`, запустите `usbipd bind --busid 4-4` в PowerShell от имени администратора.
2. Выполните `usbipd attach --wsl --busid 4-4` в обычном PowerShell.
3. В **WSL** повторите `espctl ports`. Используйте найденный путь `/dev/ttyUSB…` или `/dev/ttyACM…`. После переподключения USB может понадобиться повторный `attach`.

## Автоматические заголовки и зависимости

Zed запускает `espctl lsp`, который передаёт запросы в clangd. Если clangd пропустил вставку заголовка, `espctl` ищет однозначное объявление функции в публичных заголовках `esp_*.h`, `driver/*.h` и `nvs*.h` текущего SDK. Если метаданные сборки отсутствуют или указывают на другой SDK, продолжает работать обычный clangd.

Чтобы повторить пример из [демонстрации](docs/assets/completion.gif), замените тело `app_main` в `main/hello_zed.c` этими двумя строками.

```c
int64_t uptime = 0;
ESP_LOGI("demo", "Uptime: %lld us", uptime);
```

1. Дайте clangd проиндексировать SDK. Вместо `0` наберите `esp_timer_get_t` и выберите `esp_timer_get_time()` в [списке подсказок](https://zed.dev/docs/completions) (`Ctrl+Space`). Проверьте, появился ли `#include "esp_timer.h"` в начале файла.
2. Сохраните исходник и открытый `CMakeLists.txt`. Из вкладки исходника запустите **ESP-IDF: Check C/C++ File**. Если заголовок уже доступен, в том числе через другой компонент, правка не нужна.
3. Если проверка предложила добавить `esp_timer`, просмотрите список и запустите **ESP-IDF: Fix Dependencies**. Задача добавит найденные зависимости файла в `PRIV_REQUIRES` компонента, выполнит `idf.py reconfigure` и проверит пути ещё раз.

```sh
espctl check main/hello_zed.c
espctl check --fix main/hello_zed.c
```

| Начало имени | Функция | Заголовок | Компонент |
| --- | --- | --- | --- |
| `esp_timer_get_t` | `esp_timer_get_time` | `esp_timer.h` | `esp_timer` |
| `esp_wifi_star` | `esp_wifi_start` | `esp_wifi.h` | `esp_wifi` |
| `gpio_set_l` | `gpio_set_level` | `driver/gpio.h` | `esp_driver_gpio` |

**Когда меняется CMake**

- Выбор подсказки меняет только открытый документ. Команда `espctl check --fix` учитывает прямые безусловные директивы `#include` в исходнике и пропускает уже доступные заголовки.
- Если заголовок есть в нескольких компонентах или `idf_component_register` содержит переменные либо встречается несколько раз, добавьте зависимости вручную. Для публичных заголовков проверьте [`REQUIRES`](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/build-system.html#component-requirements).
- При ошибке повторной конфигурации `espctl` восстанавливает прежний CMake-файл, если с момента правки его никто не изменил. Устраните причину ошибки и запустите `espctl reconfigure`.

## Сниппеты

В палитре команд Zed выберите [`zed: install dev extension`](https://zed.dev/docs/extensions/developing-extensions) и укажите корень этого репозитория с [extension.toml](extension.toml). В файле C или C++ наберите `esp_`, выберите шаблон и переходите между полями клавишей `Tab`.

Можно установить только нужные шаблоны. Через [`snippets: open folder`](https://zed.dev/docs/snippets) откройте папку сниппетов Zed и перенесите туда записи из [c.json](snippets/c.json) и [c++.json](snippets/c++.json). Если у вас уже есть одноимённые файлы, объедините записи. Выберите один способ установки, чтобы избежать дубликатов.

| Префикс | Где использовать |
| --- | --- |
| `esp_blink` | В пустом файле. Полная программа мигания светодиодом с выбором GPIO и интервала |
| `esp_main`, `esp_headers` | На уровне файла. Точка входа и заголовки для остальных шаблонов |
| `esp_gpio_out`, `esp_gpio_in` | В функции. Настройка выхода с начальным уровнем или входа с подтяжкой |
| `esp_gpio_write`, `esp_gpio_read` | В функции. Запись и чтение уровня GPIO |
| `esp_delay` | В задаче FreeRTOS. Задержка в миллисекундах |
| `esp_task`, `esp_task_start` | Определение функции задачи перед `app_main` и запуск задачи из `app_main` |
| `esp_logi`, `esp_loge` | В функции. Информационное сообщение или сообщение об ошибке |
| `esp_check` | В функции. Проверка результата через `ESP_ERROR_CHECK` |

Для `esp_blink` замените содержимое файла из шаблона проекта, чтобы осталась одна функция `app_main`. По умолчанию выбран GPIO 2 с интервалом 500 мс. Сверьте номер вывода со схемой платы. Этот пример рассчитан на обычный светодиод с управлением уровнем GPIO.

## Команды и задачи Zed

Откройте `task: spawn` в проекте прошивки. В таблице `FILE` — путь к сохранённому исходнику, который Zed подставляет из активной вкладки. Полный список параметров доступен через `espctl --help` и справку каждой команды, например `espctl monitor --help`.

| Задача Zed | Команда в терминале | Действие |
| --- | --- | --- |
| ESP-IDF: Doctor | `espctl doctor` | Проверить SDK, Python и порты |
| ESP-IDF: Init Project | `espctl init --zed` | Создать проект на C |
| ESP-IDF: Init C++ Project | `espctl init --zed --cpp` | Создать проект на C++ |
| ESP-IDF: Configure C/C++ (clangd) | `espctl clangd` | Настроить подсказки и переход к определениям |
| ESP-IDF: Check C/C++ File | `espctl check FILE` | Проверить настройки и зависимости исходника |
| ESP-IDF: Fix Dependencies | `espctl check --fix FILE` | Обновить зависимости компонента и конфигурацию сборки |
| ESP-IDF: Ports | `espctl ports` | Показать порты и сохранённый выбор |
| ESP-IDF: Set Port | `espctl set-port` | Выбрать порт для проекта |
| ESP-IDF: Detect Chip | `espctl detect` | Определить модель чипа и прочитать MAC-адрес |
| ESP-IDF: Set Target | `espctl set-target` | Выбрать чип для сборки |
| ESP-IDF: Menuconfig | `espctl menuconfig` | Открыть меню настроек прошивки |
| ESP-IDF: Reconfigure | `espctl reconfigure` | Обновить конфигурацию CMake и базу компиляции |
| ESP-IDF: Build | `espctl build` | Собрать прошивку |
| ESP-IDF: Size | `espctl size` | Показать использование памяти |
| ESP-IDF: Flash | `espctl flash` | Собрать при необходимости и прошить плату |
| ESP-IDF: Monitor | `espctl monitor` | Открыть монитор порта |
| ESP-IDF: Flash & Monitor | `espctl flash-monitor` | Прошить плату и открыть монитор |
| ESP-IDF: Clean | `espctl clean` | Удалить результаты компиляции |
| ESP-IDF: Full Clean | `espctl fullclean` | Очистить весь каталог сборки |
| ESP-IDF: Erase Flash | `espctl erase-flash` | Стереть все данные флеш-памяти платы |

**Перед подтверждением проверьте проект и порт.** `fullclean` и `erase-flash` запрашивают подтверждение. `set-target` делает это при наличии `build/` или `sdkconfig`. В терминале флаг `--yes` пропускает запрос. В задачах Zed подтверждения включены.

## Диагностика

Для проверки установки запустите `espctl doctor`. В проекте используйте `espctl check` для проверки SDK, настроек clangd и базы компиляции. Команда также показывает число файлов в кэше индекса. Вызов `espctl check FILE` дополнительно проверяет зависимости сохранённого исходника. Если `check` завершился с кодом 1, прочитайте сообщение перед изменением файлов.

| Симптом | Что проверить |
| --- | --- |
| `espctl: command not found` в Zed | Выполните `command -v espctl` в терминале редактора. Проверьте `PATH`, `go env GOBIN GOPATH` и выбранный дистрибутив WSL. |
| В списке есть только **Doctor** | В этом репозитории [локальная задача](.zed/tasks.json) запускает `go run`. Откройте корень проекта прошивки и установите задачи через `espctl zed-tasks`. |
| Одна задача встречается дважды | Сравните `zed: open tasks` и `zed: open project tasks`. Оставьте по одной копии каждой задачи в глобальном файле или в проекте. |
| `doctor` сообщает о неподдерживаемой версии Python | Сверьте пути `ESP-IDF` и `Python` в начале вывода. Активируйте окружение нужного SDK. Если интерпретатор из виртуального окружения пропал, восстановите установку через EIM. |
| `Serial ports: none found` | Проверьте кабель и [подключение USB к WSL](#usb-в-wsl2). В Linux `espctl ports` ищет `/dev/ttyUSB*` и `/dev/ttyACM*`. |
| `Permission denied` или порт занят | Закройте другие мониторы. Сравните группу устройства (`ls -l /dev/ttyUSB0`) с группами пользователя (`id`). |
| `init --zed` создал проект, но подсказок нет | Проверьте доверие к папке, `esp-clangd`, `esp-clang-libs` и GCC для своего чипа. Повторите `espctl clangd` в созданном каталоге и перезапустите языковой сервер. |
| Подсказки есть только для кода проекта | Сравните `.zed/settings.json` с выводом `espctl clangd --print`. Для индексации исходников SDK нужен аргумент `--compile-commands-dir=build` в `lsp.clangd.binary.arguments`. |
| `outside the build` или `missing compile command` | Добавьте файл в `SRCS` компонента, выполните `espctl reconfigure` и повторите `espctl check FILE`. |
| `digitalWrite`, `pinMode` или `HIGH` не определены | В обычном проекте ESP-IDF используйте `app_main`, `gpio_set_direction`, `gpio_set_level` и `vTaskDelay`. Пример есть в `esp_blink`. |

### Как выбирается SDK

`espctl` сначала проверяет абсолютный `IDF_PATH`, затем реестр EIM, `idf.py` в `PATH` и каталоги `~/esp/esp-idf` и `~/esp-idf`. Неверный `IDF_PATH` останавливает поиск. Если установлено несколько версий, выберите нужную через `eim select` и убедитесь, что `IDF_PATH` не указывает на другую версию.

- В Linux и WSL реестр EIM по умолчанию находится в `~/.espressif/tools/eim_idf.json`. Для другого расположения задайте абсолютный путь к файлу в `ESPCTL_EIM_CONFIG`. Команды сборки получают окружение из скрипта активации EIM.
- Для ручной установки учитываются `IDF_TOOLS_PATH` и `IDF_PYTHON_ENV_PATH`. Команды сборки используют активированное окружение или `export.sh` выбранного SDK.
- `doctor` запускает `idf_tools.py check` и `idf_tools.py check-python-dependencies`. Для `espctl ports` и `espctl zed-tasks` SDK не нужен.

## Разработка

Исходный код находится в [cli/cmd/espctl](cli/cmd/espctl), шаблоны C и C++ — в [snippets](snippets). [Описание работы с заголовками и зависимостями](docs/next-stage.md) содержит ссылки на тесты.

Из корня репозитория запустите те же проверки, что и [GitHub Actions](.github/workflows/ci.yml). Для них достаточно Go.

```sh
cd cli
go test ./...
go vet ./...
```

Для интеграционных тестов оставайтесь в `cli/`. Потребуются Linux или WSL2, ESP-IDF с шаблоном C++, инструменты clangd и компилятор для цели по умолчанию. Плата не нужна.

```sh
ESPCTL_TEST_SDK=1 go test -count=1 -timeout 10m -run '^(TestClangdCompletions|TestSnippetFirmware)$' -v ./...
```

Тесты создают временные проекты, проверяют подсказки C и C++, вставку заголовков и повторный запуск `--fix`, затем собирают прошивки из сниппетов. Примеры сборки из README проверены в Ubuntu 22.04 под WSL2 с ESP-IDF v6.2-beta1 и целью `esp32`.

В отчёте об ошибке укажите ОС, версию ESP-IDF, модель чипа и команду для воспроизведения. Перед публикацией вывода уберите личные пути и идентификаторы устройств.
