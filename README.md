# Plugin Manager

Показывает музыкальные плагины, установленные на macOS: название, производителя, формат, версию и путь. Приложение только читает файлы и не запускает сами плагины. Полный путь выбранной строки показан под таблицей, его можно выделить и скопировать.

Нажмите на заголовок колонки, чтобы отсортировать по ней список; повторное нажатие меняет направление. Строки с одинаковым значением идут по названию, неизвестные значения (`—`) всегда в конце. При запуске список упорядочен по названию.

## Требования

- Go 1.27.5 или новее
- Xcode Command Line Tools (`xcode-select --install`)
- [golangci-lint](https://golangci-lint.run) v2, только для `make lint`

## Запуск

```bash
go run .
```

Остальные команды собраны в `Makefile`:

| Команда | Что делает |
|---|---|
| `make build` | собирает исполняемый файл `plugin-manager` |
| `make build-app` | собирает приложение `Plugin Manager.app` |
| `make test` | запускает тесты с детектором гонок |
| `make test-coverage` | запускает тесты и показывает процент покрытия |
| `make lint` | проверяет код с помощью `golangci-lint` |

`Plugin Manager.app` подписано локально и предназначено для компьютера, на котором собрано: для других компьютеров нужны сертификат разработчика и нотаризация.

Своего конфига линтера в репозитории нет: `golangci-lint` берёт ближайший `.golangci.yml` из родительских папок, а без него работает с настройками по умолчанию.

Первая сборка занимает больше времени: компилируется Fyne. Предупреждение `ignoring duplicate libraries: '-lobjc'` безвредно.

## Где ищутся плагины

| Формат | Папки |
|---|---|
| AU | `/Library/Audio/Plug-Ins/Components`, `~/Library/Audio/Plug-Ins/Components` |
| VST | `/Library/Audio/Plug-Ins/VST`, `~/Library/Audio/Plug-Ins/VST` |
| VST3 | `/Library/Audio/Plug-Ins/VST3`, `~/Library/Audio/Plug-Ins/VST3` |
| CLAP | `/Library/Audio/Plug-Ins/CLAP`, `~/Library/Audio/Plug-Ins/CLAP` |
| AAX | `/Library/Application Support/Avid/Audio/Plug-Ins` |

## Ограничения

- Встроенные Audio Units от Apple и плагины AUv3 внутри приложений не показываются.
- Файл с несколькими Audio Units даёт несколько строк с одним путём.
- У VST, VST3, CLAP и AAX нет поля с производителем, поэтому он берётся из идентификатора: `com.oraclesound.painstager` → `oraclesound`.
- Подпапки, которые сами являются символическими ссылками, не просматриваются.
