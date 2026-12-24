
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	appVersion = "2.0.1"
	defaultAdminPIN = "2468"
)

type State struct {
	Version      string          `json:"version"`
	Jobs         json.RawMessage `json:"jobs"`
	Settings     json.RawMessage `json:"settings"`
	Sequence     string          `json:"sequence"`
	Subscription Subscription    `json:"subscription"`
	AdminPIN     string          `json:"adminPin"`
}

type Subscription struct {
	ActiveUntil string `json:"activeUntil"`
	RenewalDays int    `json:"renewalDays"`
}

type UpdateManifest struct {
	Version    string `json:"version"`
	PackageURL string `json:"packageUrl"`
	Notes      string `json:"notes"`
}

var appDir, dataDir string

func main() {
	if runtime.GOOS != "windows" {
		fmt.Println("This build is for Windows.")
		return
	}
	base, _ := os.UserConfigDir()
	dataDir = filepath.Join(base, "RB Tech Solution", "Service Register")
	appDir = filepath.Join(os.Getenv("LOCALAPPDATA"), "RB Tech Solution", "Service Register", "App")
	_ = os.MkdirAll(dataDir, 0755)
	_ = os.MkdirAll(appDir, 0755)

	// Apply a staged backend update if one exists.
	applyStagedBackendUpdate()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { panic(err) }
	port := ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", health)
	mux.HandleFunc("/api/state", stateHandler)
	mux.HandleFunc("/api/subscription/renew", renewHandler)
	mux.HandleFunc("/api/subscription/pin", pinHandler)
	mux.HandleFunc("/api/update/check", updateCheck)
	mux.HandleFunc("/api/update/apply", updateApply)
	mux.Handle("/", http.FileServer(http.Dir(appDir)))

	go http.Serve(ln, mux)

	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/"
	openAppWindow(url)

	// Keep backend alive while the desktop app is running.
	select {}
}

func health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"ok": true, "version": appVersion})
}

func stateFile() string { return filepath.Join(dataDir, "state.json") }

func loadState() State {
	st := State{Version: appVersion, Jobs: json.RawMessage("[]"), Settings: json.RawMessage("{}"), AdminPIN: defaultAdminPIN}
	b, err := os.ReadFile(stateFile())
	if err == nil {
		_ = json.Unmarshal(b, &st)
	} else {
		st.Subscription.ActiveUntil = time.Now().Add(30 * 24 * time.Hour).Format(time.RFC3339)
		st.Subscription.RenewalDays = 30
	}
	if st.AdminPIN == "" { st.AdminPIN = defaultAdminPIN }
	if st.Subscription.ActiveUntil == "" {
		st.Subscription.ActiveUntil = time.Now().Add(30 * 24 * time.Hour).Format(time.RFC3339)
		st.Subscription.RenewalDays = 30
	}
	if len(st.Jobs) == 0 { st.Jobs = json.RawMessage("[]") }
	if len(st.Settings) == 0 { st.Settings = json.RawMessage("{}") }
	return st
}

func saveState(st State) error {
	st.Version = appVersion
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil { return err }
	tmp := stateFile() + ".tmp"
	if err = os.WriteFile(tmp, b, 0600); err != nil { return err }
	return os.Rename(tmp, stateFile())
}

func stateHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		st := loadState()
		writeJSON(w, st)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405); return
	}
	var in struct {
		Version      string          `json:"version"`
		Jobs         json.RawMessage `json:"jobs"`
		Settings     json.RawMessage `json:"settings"`
		Sequence     string          `json:"sequence"`
		Subscription Subscription    `json:"subscription"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "invalid state", 400); return
	}
	st := loadState()
	if in.Jobs != nil { st.Jobs = in.Jobs }
	if in.Settings != nil { st.Settings = in.Settings }
	st.Sequence = in.Sequence
	if in.Subscription.ActiveUntil != "" || in.Subscription.RenewalDays != 0 {
		st.Subscription = in.Subscription
	}
	if err := saveState(st); err != nil {
		http.Error(w, "could not save data", 500); return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func renewHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { http.Error(w, "method not allowed", 405); return }
	var in struct{ Days int `json:"days"`; PIN string `json:"pin"` }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil { http.Error(w, "invalid request", 400); return }
	st := loadState()
	if in.PIN == "" || in.PIN != st.AdminPIN {
		http.Error(w, `{"error":"Invalid Admin PIN."}`, 403); return
	}
	if in.Days < 1 || in.Days > 3650 { http.Error(w, `{"error":"Invalid renewal days."}`, 400); return }
	now := time.Now()
	if t, err := time.Parse(time.RFC3339, st.Subscription.ActiveUntil); err == nil && t.After(now) {
		now = t
	}
	st.Subscription.ActiveUntil = now.Add(time.Duration(in.Days) * 24 * time.Hour).Format(time.RFC3339)
	st.Subscription.RenewalDays = in.Days
	if err := saveState(st); err != nil { http.Error(w, "save failed", 500); return }
	writeJSON(w, map[string]any{"ok": true, "subscription": st.Subscription})
}


func pinHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { http.Error(w, "method not allowed", 405); return }
	var in struct{ OldPIN string `json:"oldPin"`; NewPIN string `json:"newPin"` }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil { http.Error(w, `{"error":"Invalid request."}`, 400); return }
	if len(in.NewPIN) < 4 || len(in.NewPIN) > 64 { http.Error(w, `{"error":"Invalid new PIN."}`, 400); return }
	st := loadState()
	if in.OldPIN != st.AdminPIN { http.Error(w, `{"error":"Invalid current PIN."}`, 403); return }
	st.AdminPIN = in.NewPIN
	if err := saveState(st); err != nil { http.Error(w, `{"error":"Could not save PIN."}`, 500); return }
	writeJSON(w, map[string]any{"ok":true})
}

func updateCheck(w http.ResponseWriter, r *http.Request) {
	u := r.URL.Query().Get("url")
	if !strings.HasPrefix(u, "https://") { http.Error(w, "invalid update URL", 400); return }
	m, err := fetchManifest(u)
	if err != nil { writeJSON(w, map[string]any{"available": false, "error": err.Error()}); return }
	available := compareVersion(m.Version, appVersion) > 0
	writeJSON(w, map[string]any{"available": available, "version": m.Version, "notes": m.Notes, "packageUrl": m.PackageURL})
}

func updateApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { http.Error(w, "method not allowed", 405); return }
	var in struct{ URL string `json:"url"` }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil { http.Error(w, "invalid request", 400); return }
	m, err := fetchManifest(in.URL)
	if err != nil { http.Error(w, err.Error(), 400); return }
	if compareVersion(m.Version, appVersion) <= 0 { writeJSON(w, map[string]any{"ok": true, "updated": false}); return }
	if !strings.HasPrefix(m.PackageURL, "https://") { http.Error(w, "invalid package URL", 400); return }
	resp, err := http.Get(m.PackageURL)
	if err != nil { http.Error(w, "download failed", 502); return }
	defer resp.Body.Close()
	if resp.StatusCode != 200 { http.Error(w, "update package unavailable", 502); return }
	data, err := io.ReadAll(io.LimitReader(resp.Body, 100*1024*1024))
	if err != nil { http.Error(w, "download failed", 502); return }
	if err := extractZip(data, appDir); err != nil { http.Error(w, "update extraction failed: "+err.Error(), 500); return }
	writeJSON(w, map[string]any{"ok": true, "updated": true, "version": m.Version})
}

func fetchManifest(u string) (UpdateManifest, error) {
	var m UpdateManifest
	resp, err := http.Get(u)
	if err != nil { return m, err }
	defer resp.Body.Close()
	if resp.StatusCode != 200 { return m, fmt.Errorf("manifest HTTP %d", resp.StatusCode) }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&m); err != nil { return m, err }
	if m.Version == "" || m.PackageURL == "" { return m, errors.New("invalid update manifest") }
	return m, nil
}

func compareVersion(a, b string) int {
	parse := func(s string) []int {
		s = strings.TrimPrefix(strings.TrimSpace(s), "v")
		p := strings.Split(s, ".")
		out := make([]int, 3)
		for i := 0; i < len(p) && i < 3; i++ { out[i], _ = strconv.Atoi(p[i]) }
		return out
	}
	x,y:=parse(a),parse(b)
	for i:=0;i<3;i++ { if x[i]>y[i] { return 1 }; if x[i]<y[i] { return -1 } }
	return 0
}

func extractZip(data []byte, dst string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil { return err }
	for _, f := range zr.File {
		name := filepath.Clean(f.Name)
		if name == "." || strings.HasPrefix(name, "..") || filepath.IsAbs(name) { return errors.New("unsafe zip path") }
		target := filepath.Join(dst, name)
		if !strings.HasPrefix(target, filepath.Clean(dst)+string(os.PathSeparator)) { return errors.New("unsafe zip path") }
		if f.FileInfo().IsDir() { if err:=os.MkdirAll(target,0755); err!=nil{return err}; continue }
		if err:=os.MkdirAll(filepath.Dir(target),0755); err!=nil{return err}
		rc,err:=f.Open(); if err!=nil{return err}
		b,err:=io.ReadAll(rc); rc.Close(); if err!=nil{return err}
		if err:=os.WriteFile(target,b,0644); err!=nil{return err}
	}
	return nil
}

func applyStagedBackendUpdate() {
	newExe := os.Args[0] + ".new.exe"
	if _, err := os.Stat(newExe); err == nil {
		old := os.Args[0] + ".old.exe"
		_ = os.Remove(old)
		_ = os.Rename(os.Args[0], old)
		_ = os.Rename(newExe, os.Args[0])
		_ = os.Remove(old)
	}
}

func openAppWindow(url string) {
	// Prefer Edge/Chrome app mode so the software behaves like a desktop app.
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	args := []string{"--app=" + url, "--new-window", "--disable-features=msEdgeSidebarV2"}
	for _, browser := range candidates {
		if browser == "" { continue }
		if _, err := os.Stat(browser); err == nil {
			if err := exec.Command(browser, args...).Start(); err == nil { return }
		}
	}
	// Last resort: open the local application URL in the Windows default browser.
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type","application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
