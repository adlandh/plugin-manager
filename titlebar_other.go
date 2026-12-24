//go:build !darwin

package main

import "fyne.io/fyne/v2"

// Приложение работает только на macOS, но CI собирает и проверяет его на Ubuntu.

func unifyTitleBar(fyne.Window) {}

func dragWindow(fyne.Window) {}
