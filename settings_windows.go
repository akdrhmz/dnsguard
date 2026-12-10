//go:build windows

package main

import "fmt"

// Windows'ta Qt penceresi yok: ayarlar web panelinde açılır.
func runSettingsWindow() {
	openBrowser(settingsURL)
	fmt.Println("panel:", settingsURL)
}
