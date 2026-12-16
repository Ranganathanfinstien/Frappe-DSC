//go:build darwin

package main

import (
	"debug/macho"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"fyne.io/systray"
)

// runUntilSignal shows the tray icon and blocks until quit. Cocoa only allows UI
// on the main thread, so systray.Run must be called from main's goroutine.
func runUntilSignal(onReady, onExit func()) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Println("Shutting down dsc-bridge...")
		systray.Quit()
	}()
	systray.Run(onReady, onExit)
}

// relaunchForIntelDrivers restarts the agent under Rosetta when an installed
// token driver is Intel-only: an arm64 process cannot load it. Same problem as
// the 32-bit DLL case that needs the x86 build on Windows.
func relaunchForIntelDrivers(libPaths []string) {
	if runtime.GOARCH != "arm64" {
		return
	}
	for _, path := range libPaths {
		if !isIntelOnly(path) {
			continue
		}
		// Without Rosetta, exec'ing arch would kill the agent instead of failing.
		if exec.Command("/usr/bin/arch", "-x86_64", "/usr/bin/true").Run() != nil {
			log.Printf("pkcs11: %s is Intel-only; install Rosetta (softwareupdate --install-rosetta) to use it", path)
			return
		}
		exe, err := os.Executable()
		if err != nil {
			return
		}
		log.Printf("pkcs11: %s is Intel-only, relaunching under Rosetta", path)
		args := append([]string{"arch", "-x86_64", exe}, os.Args[1:]...)
		// Exec replaces this process, so launchd keeps tracking the same PID.
		err = syscall.Exec("/usr/bin/arch", args, os.Environ())
		log.Printf("pkcs11: Rosetta relaunch failed: %v", err)
		return
	}
}

// isIntelOnly reports whether the library has an x86_64 slice and no arm64 one.
func isIntelOnly(path string) bool {
	if fat, err := macho.OpenFat(path); err == nil {
		defer fat.Close()
		intel := false
		for _, arch := range fat.Arches {
			if arch.Cpu == macho.CpuArm64 {
				return false
			}
			intel = intel || arch.Cpu == macho.CpuAmd64
		}
		return intel
	}
	thin, err := macho.Open(path)
	if err != nil {
		return false
	}
	defer thin.Close()
	return thin.Cpu == macho.CpuAmd64
}
