# Plugin Manager

Приложение для macOS, которое находит установленные музыкальные плагины и показывает их одним списком: AU, VST, VST3, CLAP и AAX.

<p align="center">
  <img src="./assets/readme/hero.svg" width="100%" alt="Окно Plugin Manager: поиск, таблица плагинов с названием, производителем, форматом, версией и путём, под таблицей полный путь выбранной строки">
</p>

<p align="center"><sub>Рисунок окна, плагины в таблице вымышленные.</sub></p>

## Что умеет

- **Искать** по названию, производителю или формату.
- **Сортировать** по любой колонке: нажмите на заголовок, повторное нажатие меняет направление. Неизвестные значения (`—`) всегда в конце.
- **Показывать, где лежит плагин.** Полный путь выбранной строки виден под таблицей, его можно выделить и скопировать.
- **Обновлять список** кнопкой «Обновить», если вы установили или удалили плагин.

Приложение только читает файлы и не запускает сами плагины.

## Установка и запуск

Нужны Go 1.27.5 или новее и Xcode Command Line Tools (`xcode-select --install`).

```bash
git clone https://github.com/adlandh/plugin-manager.git
cd plugin-manager
go run .
```

Первая сборка занимает больше времени: компилируется Fyne. Предупреждение `ignoring duplicate libraries: '-lobjc'` безвредно.

Чтобы запускать программу из Finder, соберите приложение:

```bash
make build-app
open "Plugin Manager.app"
```

`Plugin Manager.app` подписано локально и предназначено для компьютера, на котором собрано: для других компьютеров нужны сертификат разработчика и нотаризация.

## Где ищутся плагины

| Формат | Общая папка | Папка пользователя |
|---|---|---|
| AU | `/Library/Audio/Plug-Ins/Components` | `~/Library/Audio/Plug-Ins/Components` |
| VST | `/Library/Audio/Plug-Ins/VST` | `~/Library/Audio/Plug-Ins/VST` |
| VST3 | `/Library/Audio/Plug-Ins/VST3` | `~/Library/Audio/Plug-Ins/VST3` |
| CLAP | `/Library/Audio/Plug-Ins/CLAP` | `~/Library/Audio/Plug-Ins/CLAP` |
| AAX | `/Library/Application Support/Avid/Audio/Plug-Ins` | — |

## Ограничения

- Встроенные Audio Units от Apple и плагины AUv3 внутри приложений не показываются.
- Файл с несколькими Audio Units даёт несколько строк с одним путём.
- У VST, VST3, CLAP и AAX нет поля с производителем, поэтому он берётся из идентификатора: `com.oraclesound.painstager` → `oraclesound`.
- Подпапки, которые сами являются символическими ссылками, не просматриваются.
