# Plugin Manager

Показывает музыкальные плагины, установленные на macOS: название, производителя, формат, версию и путь. Приложение только читает файлы и не запускает сами плагины. Полный путь выбранной строки показан под таблицей, его можно выделить и скопировать.

Нажмите на заголовок колонки, чтобы отсортировать по ней список; повторное нажатие меняет направление. Строки с одинаковым значением идут по названию, неизвестные значения (`—`) всегда в конце. При запуске список упорядочен по названию.

## Требования

- Go 1.27.5 или новее
- Xcode Command Line Tools (`xcode-select --install`)

## Запуск

```bash
go run .
```

Собрать исполняемый файл:

```bash
go build -o plugin-manager .
```

Запустить тесты:

```bash
go test ./...
```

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
