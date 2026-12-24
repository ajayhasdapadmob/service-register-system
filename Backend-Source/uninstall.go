
package main
import("fmt";"os";"os/exec";"path/filepath")
func main(){
 root:=filepath.Dir(os.Args[0]);app:=filepath.Join(root,"App")
 fmt.Println("RB Tech Solution - Service Register Uninstaller")
 fmt.Println("Removing application files only...")
 _=exec.Command("cmd","/c","rmdir","/s","/q",app).Run()
 d:=os.Getenv("USERPROFILE")
 _=exec.Command("powershell","-NoProfile","-Command",`$d=[Environment]::GetFolderPath("Desktop");Remove-Item (Join-Path $d "RB Tech Solution - Service Register.lnk") -Force -ErrorAction SilentlyContinue;$m=Join-Path ([Environment]::GetFolderPath("StartMenu")) "Programs";Remove-Item (Join-Path $m "RB Tech Solution - Service Register.lnk") -Force -ErrorAction SilentlyContinue`).Run()
 _=d
 fmt.Println("Done. Saved data was NOT deleted.")
 fmt.Println("Press Enter to close.");fmt.Scanln()
}
