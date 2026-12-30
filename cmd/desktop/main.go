package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	arsipsurat "arsip-surat"
	"arsip-surat/internal/config"
	"arsip-surat/internal/database"
	"arsip-surat/internal/handler"
)

func main() {
	serverMode := flag.Bool("server", false, "Jalankan sebagai server HTTP biasa (tanpa jendela desktop)")
	flag.Parse()

	// Anchor data & uploads folders next to the executable so the folder is portable on any PC.
	exePath, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exePath)
		_ = os.Chdir(exeDir)
	}

	cfg, err := config.Load()
	if err != nil {
		showFatal("Gagal memuat konfigurasi: " + err.Error())
		os.Exit(1)
	}

	// Write lightweight diagnostic log to data/app.log (since windowsgui hides stdout).
	logFile, err := os.OpenFile(filepath.Join(cfg.DataDir, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err == nil {
		defer logFile.Close()
		log.SetOutput(logFile)
	}

	portFile := filepath.Join(cfg.DataDir, "app.port")
	// Single-instance check: if an instance is already listening, just open a window to it.
	if !*serverMode {
		if existingURL := checkExistingInstance(portFile); existingURL != "" {
			log.Printf("Instance aktif ditemukan di %s, membuka jendela baru.", existingURL)
			profileDir := resolveProfileDir(cfg.DataDir)
			if bp := findAppBrowser(); bp != "" {
				launchAppWindow(bp, existingURL, profileDir)
			} else {
				openDefaultBrowser(existingURL)
			}
			return
		}
	}

	db, err := database.Open(cfg)
	if err != nil {
		showFatal("Gagal membuka database: " + err.Error())
		os.Exit(1)
	}
	defer db.Close()

	if err := database.SeedOpenSIDTemplates(db, arsipsurat.OpenSIDSeedJSON); err != nil {
		log.Printf("warning: seed opensid templates: %v", err)
	}

	srv, err := handler.NewServer(db, cfg, arsipsurat.TemplateFS, arsipsurat.StaticFS)
	if err != nil {
		showFatal("Gagal menyiapkan aplikasi: " + err.Error())
		os.Exit(1)
	}

	listenAddr := "127.0.0.1:0"
	if *serverMode {
		listenAddr = cfg.Addr
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		showFatal("Gagal membuka port lokal: " + err.Error())
		os.Exit(1)
	}
	appURL := fmt.Sprintf("http://%s/", ln.Addr().String())
	if *serverMode {
		appURL = fmt.Sprintf("http://localhost%s/", cfg.Addr)
	}
	_ = os.WriteFile(portFile, []byte(appURL), 0o640)
	defer os.Remove(portFile)

	httpServer := &http.Server{
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("Arsip Surat Desa (Desktop) berjalan di %s", appURL)
		if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("server error: %v", err)
		}
	}()

	waitReady(appURL)

	if *serverMode {
		waitSignal()
	} else if browserPath := findAppBrowser(); browserPath != "" {
		profileDir := resolveProfileDir(cfg.DataDir)
		startTime := time.Now()
		cmd, err := launchAppWindow(browserPath, appURL, profileDir)
		if err != nil {
			log.Printf("gagal membuka jendela app (%s): %v", browserPath, err)
			openDefaultBrowser(appURL)
			waitSignal()
		} else {
			_ = cmd.Wait()
			// Edge/Chrome often hands off to an existing process and exits immediately (< 3s).
			// Watch the isolated window-profile process so the local server stays alive!
			if time.Since(startTime) < 4*time.Second {
				log.Printf("Browser handoff terdeteksi; memantau jendela profil %s", profileDir)
				watchBrowserProfile(profileDir)
			}
		}
	} else {
		openDefaultBrowser(appURL)
		waitSignal()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	log.Println("Aplikasi ditutup dengan aman.")
}

func resolveProfileDir(dataDir string) string {
	profileDir := filepath.Join(dataDir, "window-profile")
	if abs, err := filepath.Abs(profileDir); err == nil {
		profileDir = abs
	}
	if err := os.MkdirAll(profileDir, 0o750); err == nil {
		return profileDir
	}
	// Fallback for read-only install directories (e.g. Program Files).
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		fb := filepath.Join(la, "ArsipSuratDesa", "window-profile")
		_ = os.MkdirAll(fb, 0o750)
		return fb
	}
	return profileDir
}

func launchAppWindow(browserPath, appURL, profileDir string) (*exec.Cmd, error) {
	args := []string{
		"--app=" + appURL,
		"--new-window",
		"--user-data-dir=" + profileDir,
		"--start-maximized",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-features=Translate",
		"--no-proxy-server",
	}
	cmd := exec.Command(browserPath, args...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// watchBrowserProfile polls for any Edge/Chrome process running with the isolated profile directory.
// Keeps the server running across Edge process handoffs and shuts down cleanly once the window closes.
func watchBrowserProfile(profileDir string) {
	needle := strings.ToLower(profileDir)
	needle = strings.ReplaceAll(needle, "'", "''")
	// Give the window time to spawn completely.
	time.Sleep(3 * time.Second)

	psScript := fmt.Sprintf(
		`$n = '%s'; $p = Get-CimInstance Win32_Process -Filter "Name='msedge.exe' OR Name='chrome.exe'" -ErrorAction SilentlyContinue | Where-Object { $_.CommandLine -and $_.CommandLine.ToLower().Contains($n) }; if ($p) { 'ALIVE' } else { 'GONE' }`,
		needle,
	)

	// Require 2 consecutive GONE checks (~6s) to avoid transient exits during handoff.
	goneCount := 0
	for {
		cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", psScript)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		out, err := cmd.Output()
		if err != nil {
			// If PowerShell CIM query fails on a locked-down PC, stay alive rather than abruptly closing.
			time.Sleep(5 * time.Second)
			continue
		}
		if strings.TrimSpace(string(out)) == "ALIVE" {
			goneCount = 0
		} else {
			goneCount++
			if goneCount >= 2 {
				return
			}
		}
		time.Sleep(3 * time.Second)
	}
}

func checkExistingInstance(portFile string) string {
	b, err := os.ReadFile(portFile)
	if err != nil {
		return ""
	}
	u := strings.TrimSpace(string(b))
	if u == "" {
		return ""
	}
	client := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := client.Get(u + "login")
	if err != nil {
		return ""
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return u
	}
	return ""
}

func waitReady(url string) {
	client := &http.Client{Timeout: 300 * time.Millisecond}
	for i := 0; i < 30; i++ {
		resp, err := client.Get(url + "login")
		if err == nil {
			_ = resp.Body.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func waitSignal() {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
}

func findAppBrowser() string {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, p := range candidates {
		if p != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

func openDefaultBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func showFatal(msg string) {
	log.Println("FATAL:", msg)
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command",
		fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.MessageBox]::Show(%q,'Arsip Surat Desa','OK','Error')`, msg))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
}
