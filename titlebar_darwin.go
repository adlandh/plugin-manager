package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#include <stdint.h>
#import <AppKit/AppKit.h>

// Панель инструментов нужна пустой: с ней зона заголовка выше, и кнопки окна
// встают по центру шапки. В полноэкранном режиме она закрыла бы содержимое.
static void unifyTitleBar(uintptr_t handle) {
	NSWindow *win = (NSWindow *)handle;
	NSSize size = win.contentView.frame.size;

	win.titleVisibility = NSWindowTitleHidden;
	win.titlebarAppearsTransparent = YES;
	win.styleMask |= NSWindowStyleMaskFullSizeContentView;
	win.toolbar = [[[NSToolbar alloc] initWithIdentifier:@"titlebar"] autorelease];
	win.toolbarStyle = NSWindowToolbarStyleUnifiedCompact;
	win.titlebarSeparatorStyle = NSTitlebarSeparatorStyleNone;
	[win setContentSize:size];

	NSNotificationCenter *center = [NSNotificationCenter defaultCenter];
	[center addObserverForName:NSWindowWillEnterFullScreenNotification object:win queue:nil
	                usingBlock:^(NSNotification *n) { [(NSWindow *)n.object toolbar].visible = NO; }];
	[center addObserverForName:NSWindowDidExitFullScreenNotification object:win queue:nil
	                usingBlock:^(NSNotification *n) { [(NSWindow *)n.object toolbar].visible = YES; }];
}

static void dragWindow(uintptr_t handle) {
	NSWindow *win = (NSWindow *)handle;
	NSEvent *event = NSApp.currentEvent;
	if (event.type != NSEventTypeLeftMouseDown) {
		return;
	}

	if (event.clickCount == 2) {
		[win performZoom:nil];
	} else {
		[win performWindowDragWithEvent:event];
	}
}
*/
import "C"

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

// unifyTitleBar убирает заголовок macOS, оставляя кнопки окна поверх содержимого.
// Вызывать, когда окно уже показано.
func unifyTitleBar(w fyne.Window) {
	runNative(w, func(handle C.uintptr_t) { C.unifyTitleBar(handle) })
}

// dragWindow обрабатывает нажатие на шапку: тянет окно, по двойному нажатию
// меняет его размер. Вызывать из обработчика нажатия.
func dragWindow(w fyne.Window) {
	runNative(w, func(handle C.uintptr_t) { C.dragWindow(handle) })
}

func runNative(w fyne.Window, f func(handle C.uintptr_t)) {
	native, ok := w.(driver.NativeWindow)
	if !ok {
		return // тестовое окно
	}

	native.RunNative(func(context any) {
		if c, ok := context.(driver.MacWindowContext); ok && c.NSWindow != 0 {
			f(C.uintptr_t(c.NSWindow))
		}
	})
}
