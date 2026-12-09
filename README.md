# ESP-IDF Tools for Zed

Первый этап проекта — самостоятельная утилита `espctl` для диагностики установленного ESP-IDF.

## Запуск

Нужен Go 1.22 или новее. Из корня репозитория:

```sh
cd cli
go run ./cmd/espctl doctor
```

Для установки команды выполните `go install ./cmd/espctl` из каталога `cli`. После этого запустите `espctl doctor` из любого каталога, если каталог установки бинарников Go добавлен в `PATH`.

В Zed откройте корень репозитория и запустите **ESP-IDF: Doctor** через `task: spawn`. Вывод появится во встроенном терминале. Если репозиторий находится в WSL, откройте его как WSL-проект, чтобы задача использовала Go и ESP-IDF из того же окружения.

## Что проверяет doctor

- Ищет SDK по абсолютному `IDF_PATH`, затем по реестру ESP-IDF Installation Manager (EIM), затем по `idf.py` в `PATH` и в каталогах `~/esp/esp-idf` и `~/esp-idf`. Для реестра EIM в нестандартном месте задайте его абсолютный путь в `ESPCTL_EIM_CONFIG`. При нескольких готовых установках без выбранной версии используйте `eim select` или `IDF_PATH`.
- Запускает штатные проверки `idf_tools.py check` и `idf_tools.py check-python-dependencies`. Для ручной установки учитывает `IDF_TOOLS_PATH` и `IDF_PYTHON_ENV_PATH`. Если Python был обновлён после установки SDK, активируйте исходное окружение Espressif и повторите проверку. При проверке Python-зависимостей сам ESP-IDF может обновить свои локальные метаданные.
- Перечисляет порты-кандидаты. Linux использует `/dev/ttyACM*` и `/dev/ttyUSB*`, macOS использует `/dev/cu.*`, а Windows получает COM-порты через PowerShell. Команда не открывает порты, поэтому модель чипа и права доступа к порту остаются неизвестными.

Код выхода `0` означает, что проверки SDK выполнены успешно. Пустой список портов допустим. Код `1` означает ошибку диагностики, а `2` — ошибку вызова команды. Для проверки кодов выхода используйте установленный или собранный бинарник, поскольку `go run` оборачивает ошибки запуска.

Если SDK не найден, `doctor` подскажет, как установить EIM и запустить `eim wizard`. Для WSL-проекта выполните команды в терминале WSL. [Инструкция Espressif](https://docs.espressif.com/projects/idf-im-ui/en/latest/#getting-started).

Справка: [инструменты ESP-IDF](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/api-guides/tools/idf-tools.html), [выбор версии в EIM](https://docs.espressif.com/projects/idf-im-ui/en/latest/cli_commands.html), [последовательное подключение](https://docs.espressif.com/projects/esp-idf/en/stable/esp32/get-started/establish-serial-connection.html).

## Тесты

```sh
cd cli
go test ./...
```
