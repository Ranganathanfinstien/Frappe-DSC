//go:build !darwin

package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"fyne.io/systray"
)

// runUntilSignal shows the tray icon and blocks until SIGINT/SIGTERM.
func runUntilSignal(onReady, onExit func()) {
	go systray.Run(onReady, onExit)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down dsc-bridge...")
	systray.Quit()
}

// relaunchForIntelDrivers is macOS-only (Rosetta).
func relaunchForIntelDrivers([]string) {}
