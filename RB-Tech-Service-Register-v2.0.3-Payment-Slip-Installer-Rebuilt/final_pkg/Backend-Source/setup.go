package main

import (
    "archive/zip"
    "bytes"
    _ "embed"
    "fmt"
    "io"
    "os"
    "os/exec"
    "path/filepath"
    "runtime"
    "strings"
    "syscall"
    "unsafe"
)

const appName = "RB Tech Solution - Service Register"

//go:embed app.zip
var appZip []byte

var (
    user32 = syscall.NewLazyDLL("user32.dll")
    procMessageBoxW = user32.NewProc("MessageBoxW")
)

func msg(title, body string) {
    t, _ := syscall.UTF16PtrFromString(title)
    b, _ := syscall.UTF16PtrFromString(body)
    procMessageBoxW.Call(0, uintptr(unsafePtr(b)), uintptr(unsafePtr(t)), 0x40)
}

func unsafePtr(p *uint16) unsafe.Pointer { return unsafe.Pointer(p) }

func main() {
    if runtime.GOOS != "windows" { return }
    local := os.Getenv("LOCALAPPDATA")
    if local == "" { msg(appName, "Windows LOCALAPPDATA is not available."); return }

    root := filepath.Join(local, "RB Tech Solution", "Service Register")
    app := filepath.Join(root, "App")
    if err := os.MkdirAll(app, 0755); err != nil { msg(appName, "Could not create application folder:\n"+err.Error()); return }

    if err := extract(appZip, app); err != nil { msg(appName, "Installation failed:\n"+err.Error()); return }
    exe := filepath.Join(app, "RB Tech Service Register.exe")
    if _, err := os.Stat(exe); err != nil { msg(appName, "Installation failed: application executable is missing."); return }

    createShortcuts(exe, root)
    if err := exec.Command(exe).Start(); err != nil { msg(appName, "Installed, but the application could not be started:\n"+err.Error()); return }
}

func extract(data []byte, dst string) error {
    zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
    if err != nil { return err }
    for _, f := range zr.File {
        clean := filepath.Clean(f.Name)
        if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) { return fmt.Errorf("unsafe package path") }
        target := filepath.Join(dst, clean)
        if f.FileInfo().IsDir() { if err := os.MkdirAll(target, 0755); err != nil { return err }; continue }
        if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil { return err }
        rc, err := f.Open(); if err != nil { return err }
        b, err := io.ReadAll(rc); rc.Close(); if err != nil { return err }
        if err := os.WriteFile(target, b, 0644); err != nil { return err }
    }
    return nil
}

func createShortcuts(exe, work string) {
    ps := fmt.Sprintf(`$w=New-Object -ComObject WScript.Shell;$d=[Environment]::GetFolderPath("Desktop");$s=$w.CreateShortcut((Join-Path $d "RB Tech Solution - Service Register.lnk"));$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.Description='%s';$s.Save();$m=Join-Path ([Environment]::GetFolderPath("StartMenu")) "Programs";New-Item -ItemType Directory -Force -Path $m | Out-Null;$s2=$w.CreateShortcut((Join-Path $m "RB Tech Solution - Service Register.lnk"));$s2.TargetPath='%s';$s2.WorkingDirectory='%s';$s2.Description='%s';$s2.Save();`, psEsc(exe), psEsc(work), appName, psEsc(exe), psEsc(work), appName)
    _ = exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", ps).Run()
}
func psEsc(s string) string { return strings.ReplaceAll(s, `'`, `''`) }
