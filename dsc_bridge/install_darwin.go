//go:build darwin

package main

// Post-install / pre-uninstall hooks invoked by the macOS .pkg installer and
// uninstall.sh.
//
//   - Autostart: a LaunchAgent. The .pkg runs as root, so it goes in
//     /Library/LaunchAgents and applies to every user; a non-root run writes to
//     ~/Library/LaunchAgents. LaunchAgents run in the user's GUI session, which
//     the tray icon needs.
//   - Cert trust: each user has their own cert, trusted in their login keychain
//     by the agent on startup (EnsureUserTrust). The installer cannot do this:
//     it runs as root and would generate and trust root's cert instead.
//   - Firewall: the agent only listens on 127.0.0.1, nothing to do.

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const launchAgentLabel = "com.esign.dsc-bridge"

func PostInstall() error {
	exe, err := exeFullPath()
	if err != nil {
		return fmt.Errorf("resolve exe path: %w", err)
	}
	path, err := writeLaunchAgent(exe)
	if err != nil {
		return fmt.Errorf("write LaunchAgent: %w", err)
	}
	if uid, ok := guiUID(); ok {
		// Stop any older copy first so an upgrade starts the new binary.
		unloadLaunchAgent(uid)
		if err := loadLaunchAgent(uid, path); err != nil {
			log.Printf("launchctl: %v (the bridge will start at next login)", err)
		}
	}
	log.Println("post-install: complete")
	return nil
}

func PreUninstall() error {
	if uid, ok := guiUID(); ok {
		unloadLaunchAgent(uid)
	}
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		log.Printf("plist-remove: %v", err)
	}
	// Trust and data are per-user; uninstall.sh also runs this as the user.
	if os.Geteuid() != 0 {
		if cfg, err := LoadConfig(); err == nil && fileExists(cfg.TLSCertPath) {
			if out, err := exec.Command("security", "remove-trusted-cert", cfg.TLSCertPath).CombinedOutput(); err != nil {
				log.Printf("keychain-remove: %v (%s)", err, strings.TrimSpace(string(out)))
			}
		}
	}
	log.Println("pre-uninstall: complete")
	return nil
}

// EnsureUserTrust trusts this user's bridge cert for TLS on localhost so Safari
// and Chrome accept it. macOS asks the user to confirm with their password the
// first time, so it runs in the background and never blocks the server.
func EnsureUserTrust() {
	cfg, err := LoadConfig()
	if err != nil {
		return
	}
	if exec.Command("security", "verify-cert", "-c", cfg.TLSCertPath, "-p", "ssl", "-s", "localhost", "-L").Run() == nil {
		return // already trusted
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	keychain := filepath.Join(home, "Library", "Keychains", "login.keychain-db")
	if !fileExists(keychain) {
		log.Printf("keychain-trust: %s not found, skipping", keychain)
		return
	}
	go func() {
		out, err := exec.Command("security", "add-trusted-cert",
			"-r", "trustRoot", "-p", "ssl", "-k", keychain, cfg.TLSCertPath).CombinedOutput()
		if err != nil {
			log.Printf("keychain-trust: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	}()
}

// guiUID returns the uid of the user whose desktop session should run the agent.
// Under the installer (root) that is the owner of the console.
func guiUID() (int, bool) {
	if uid := os.Getuid(); uid != 0 {
		return uid, true
	}
	info, err := os.Stat("/dev/console")
	if err != nil {
		return 0, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid == 0 {
		return 0, false // nobody logged in
	}
	return int(stat.Uid), true
}

func launchAgentPath() (string, error) {
	dir := "/Library/LaunchAgents"
	if os.Geteuid() != 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, "Library", "LaunchAgents")
	}
	return filepath.Join(dir, launchAgentLabel+".plist"), nil
}

func writeLaunchAgent(exePath string) (string, error) {
	path, err := launchAgentPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}

	// RunAtLoad starts on login. KeepAlive restarts after a crash, but not after
	// the user picks Quit (clean exit). The agent writes its own log file.
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>%s</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <dict>
        <key>SuccessfulExit</key>
        <false/>
    </dict>
    <key>LimitLoadToSessionType</key>
    <string>Aqua</string>
</dict>
</plist>
`, launchAgentLabel, exePath)

	if err := os.WriteFile(path, []byte(plist), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func loadLaunchAgent(uid int, plistPath string) error {
	out, err := exec.Command("launchctl", "bootstrap", "gui/"+strconv.Itoa(uid), plistPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl bootstrap: %w (output: %s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// unloadLaunchAgent stops the agent; an error just means it was not loaded.
func unloadLaunchAgent(uid int) {
	exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", uid, launchAgentLabel)).Run()
}

func exeFullPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Clean(exe), nil
}
