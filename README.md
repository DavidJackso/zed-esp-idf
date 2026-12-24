# ESP-IDF Tools for Zed

`espctl` проверяет окружение ESP-IDF, создаёт проекты из штатного C-шаблона, собирает и прошивает их. Команды доступны из терминала и через задачи Zed.

## Установка

Нужны Go 1.22 или новее и установленный ESP-IDF. Выполните эти команды из корня репозитория.

```sh
cd cli
go install ./cmd/espctl
```

Добавьте каталог установки бинарников Go в `PATH` терминала и запустите `espctl doctor`. Обычно бинарник устанавливается в `~/go/bin`. Из каталога `cli` диагностику также можно запустить командой `go run ./cmd/espctl doctor`.

Doctor доступен на Linux, macOS и Windows. Создание, сборка и прошивка проектов поддерживаются на Linux и WSL2. Для работы через WSL откройте в Zed папку WSL и установите Go, `espctl` и ESP-IDF в той же среде.

## Работа из терминала

Запустите `init` из папки, где хотите создать проект. Для существующего проекта переходите сразу в его корень с `CMakeLists.txt`.

```sh
espctl init sensor-node
cd sensor-node
espctl build
espctl flash-monitor --port /dev/ttyUSB0
```

`init` создаёт новую подпапку со стандартным C-шаблоном ESP-IDF. Если имя уже занято, команда завершится с ошибкой. `build` запускает `idf.py build`, а `flash-monitor` при необходимости собирает проект, прошивает плату и открывает последовательный монитор. Для выхода из монитора нажмите `Ctrl+]`.

Порт можно указать через `--port` или `ESPPORT`. Если порт не задан, команда автоматически использует единственный найденный порт. При нескольких кандидатах команда выводит их список и просит указать порт явно.

## Задачи Zed

Откройте глобальный `tasks.json` командой `zed: open tasks` и добавьте задачи в его массив. `espctl` должен быть доступен в `PATH` терминала Zed.

```json
[
  {
    "label": "ESP-IDF: Doctor",
    "command": "espctl",
    "args": ["doctor"],
    "cwd": "$ZED_WORKTREE_ROOT"
  },
  {
    "label": "ESP-IDF: Init Project",
    "command": "espctl",
    "args": ["init"],
    "cwd": "$ZED_WORKTREE_ROOT"
  },
  {
    "label": "ESP-IDF: Build",
    "command": "espctl",
    "args": ["build"],
    "cwd": "$ZED_WORKTREE_ROOT"
  },
  {
    "label": "ESP-IDF: Flash & Monitor",
    "command": "espctl",
    "args": ["flash-monitor"],
    "cwd": "$ZED_WORKTREE_ROOT"
  }
]
```

В родительской папке запустите **ESP-IDF: Init Project** через `task: spawn` и введите имя в терминале задачи. Затем откройте новую папку как проект Zed и запустите **ESP-IDF: Build** или **ESP-IDF: Flash & Monitor**. Для явного выбора порта добавьте `--port` и путь к порту в `args` задачи прошивки или задайте `ESPPORT` в её `env`.

В этом репозитории также есть локальная задача **ESP-IDF: Doctor**, которая запускает диагностику из исходного кода через `go run`.

## Диагностика

- Doctor ищет SDK по абсолютному `IDF_PATH`, затем по реестру ESP-IDF Installation Manager (EIM), затем по `idf.py` в `PATH` и в каталогах `~/esp/esp-idf` и `~/esp-idf`. Для реестра EIM в нестандартном месте задайте его абсолютный путь в `ESPCTL_EIM_CONFIG`. При нескольких готовых установках без выбранной версии используйте `eim select` или `IDF_PATH`.
- Doctor запускает `idf_tools.py check` и `idf_tools.py check-python-dependencies`. Для ручной установки он учитывает `IDF_TOOLS_PATH` и `IDF_PYTHON_ENV_PATH`. При проверке Python-зависимостей ESP-IDF может обновить локальные метаданные.
- Doctor перечисляет порты-кандидаты. Linux использует `/dev/ttyACM*` и `/dev/ttyUSB*`, macOS использует `/dev/cu.*`, а Windows получает COM-порты через PowerShell. Успешная проверка SDK возможна и при пустом списке портов.

`init`, `build` и `flash-monitor` используют тот же порядок выбора SDK. Для EIM они получают окружение из зарегистрированного скрипта активации. Для ручной установки используется активированное окружение или `export.sh` выбранного SDK.

Если SDK отсутствует, Doctor выводит подсказку по установке EIM. Если Windows видит плату, а Doctor в WSL показывает пустой список портов, проверьте состояние устройства в `usbipd list` и при необходимости снова подключите его через `usbipd attach --wsl --busid <BUSID>`. При отказе в доступе проверьте права порта через `ls -l /dev/ttyUSB0` и группы текущего пользователя через `id`. [Установка ESP-IDF через EIM](https://docs.espressif.com/projects/idf-im-ui/en/latest/#getting-started), [подключение USB-устройств к WSL](https://learn.microsoft.com/en-us/windows/wsl/connect-usb).

## Тесты

```sh
cd cli
go test ./...
go vet ./...
```
