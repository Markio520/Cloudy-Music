// Command sandbox is a guest-only Windows installer exercise. It has no
// override for user, profile, input, installer arguments or destination.
package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	inputs       = `C:\CloudyCases`
	account      = "WDAGUtilityAccount"
	profile      = `C:\Users\WDAGUtilityAccount`
	guestFlag    = "--run-fresh-sandbox"
	setup        = `Installer\Cloudy-Music-Setup.exe`
	portable     = `Portable\Cloudy-Music-Portable.zip`
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\com.markio520.cloudymusic`
	player       = "Cloudy Music.exe"
)

func allowed(args []string, user, home, exe string) bool {
	return len(args) == 1 && args[0] == guestFlag && strings.EqualFold(user, account) && strings.EqualFold(home, profile) && strings.EqualFold(exe, filepath.Join(inputs, "acceptance.exe"))
}
func require(ok bool, message string) {
	if !ok {
		panic(message)
	}
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func absent(path string) bool {
	_, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return true
	}
	must(e)
	return false
}
func known(id *windows.KNOWNFOLDERID) string {
	p, e := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
	must(e)
	return p
}
func guest() bool {
	if len(os.Args) != 2 || os.Args[1] != guestFlag {
		return false
	}
	exe, e := os.Executable()
	if e != nil {
		return false
	}
	token, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return false
	}
	user, _, _, e := token.User.Sid.LookupAccount("")
	return e == nil && allowed(os.Args[1:], user, known(windows.FOLDERID_Profile), exe)
}
func safeName(name string) bool {
	return name != "" && filepath.IsLocal(name) && !strings.ContainsAny(name, ":/\r\n") && filepath.Clean(name) == name
}

type manifest map[string]string

func parse(raw string) (manifest, error) {
	files := manifest{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		hash, name, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "  ")
		if _, e := hex.DecodeString(hash); !ok || e != nil || len(hash) != 64 || !safeName(name) || files[name] != "" {
			return nil, errors.New("invalid checksum list")
		}
		files[name] = strings.ToUpper(hash)
	}
	for _, name := range []string{setup, portable, "Player\\" + player, `Player\Server\Cloudy Server.exe`, `Player\Server\cloudyd.exe`, `Player\Server\cloudyd-ctl.exe`} {
		if files[name] == "" {
			return nil, fmt.Errorf("missing checksum %s", name)
		}
	}
	return files, nil
}
func hashReader(f io.Reader) string {
	h := sha256.New()
	_, e := io.Copy(h, f)
	must(e)
	return fmt.Sprintf("%X", h.Sum(nil))
}
func checkFile(path, want string) {
	st, e := os.Lstat(path)
	must(e)
	require(st.Mode().IsRegular(), "expected regular file")
	f, e := os.Open(path)
	must(e)
	defer f.Close()
	require(hashReader(f) == want, "checksum mismatch: "+filepath.Base(path))
}
func inputFiles(root string) manifest {
	data, e := os.ReadFile(filepath.Join(root, "SHA256SUMS.txt"))
	must(e)
	files, e := parse(string(data))
	must(e)
	for _, name := range []string{setup, portable} {
		checkFile(filepath.Join(root, name), files[name])
	}
	return files
}

// An empty destination performs exactly the same entry and digest checks
// without extracting files. Never accept paths solely because they are in a zip.
func portableCheck(root, dir string, files manifest) {
	z, e := zip.OpenReader(filepath.Join(root, portable))
	must(e)
	defer z.Close()
	seen := map[string]bool{}
	for _, f := range z.File {
		name := filepath.FromSlash(f.Name)
		key := "Player\\" + name
		require(safeName(name) && files[key] != "" && f.Mode().IsRegular() && !seen[key] && f.UncompressedSize64 <= 256<<20, "unexpected portable entry")
		seen[key] = true
		src, e := f.Open()
		must(e)
		var input io.Reader = src
		var dst *os.File
		if dir != "" {
			path := filepath.Join(dir, name)
			must(os.MkdirAll(filepath.Dir(path), 0700))
			dst, e = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			must(e)
			input = io.TeeReader(src, dst)
		}
		got := hashReader(input)
		if dst != nil {
			must(dst.Close())
		}
		must(src.Close())
		require(got == files[key], "portable contents mismatch")
	}
	for name := range files {
		if strings.HasPrefix(name, "Player\\") {
			require(seen[name], "missing portable file: "+name)
		}
	}
}
func checkTree(root string, files manifest) {
	for key, want := range files {
		if name, ok := strings.CutPrefix(key, "Player\\"); ok {
			checkFile(filepath.Join(root, name), want)
		}
	}
}
func hidden(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Dir = filepath.Dir(path)
	return cmd
}
func installerLine(exe, dir string) string {
	// NSIS requires /D to be the last argument with no quotes, even for spaces.
	return windows.EscapeArg(exe) + " /S /D=" + dir
}
func runNSIS(path, dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := hidden(ctx, path, "/S")
	if dir != "" {
		cmd.SysProcAttr.CmdLine = installerLine(path, dir)
	}
	must(cmd.Run())
}
func entry() bool {
	k, e := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if errors.Is(e, registry.ErrNotExist) {
		return false
	}
	must(e)
	k.Close()
	return true
}
func inspectRegistration(dir, version string) {
	k, e := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	must(e)
	defer k.Close()
	expected := map[string]string{"DisplayName": "Cloudy Music", "InstallLocation": dir, "QuietUninstallString": `"` + filepath.Join(dir, "Uninstall.exe") + `" /S`}
	if version != "" {
		expected["DisplayVersion"] = version
	}
	for name, want := range expected {
		value, _, e := k.GetStringValue(name)
		must(e)
		require(strings.EqualFold(value, want), "wrong uninstall registration: "+name)
	}
}

// These fixed PowerShell expressions query the guest only. No script or
// command string is taken from the bundle, registry or caller.
func inspectGuest(link, target string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	powershell := filepath.Join(known(windows.FOLDERID_System), `WindowsPowerShell\v1.0\powershell.exe`)
	cmd := hidden(ctx, powershell, "-NoProfile", "-NonInteractive", "-Command", `
 $ErrorActionPreference='Stop'
 if(Get-Process | Where-Object ProcessName -in @('Cloudy Server','Cloudy-Server','cloudyd','cloudyd-ctl')){throw 'Server process detected'}
 if(Get-Service | Where-Object { $_.Name -match 'cloudyd|cloudy.?server' -or $_.DisplayName -match 'cloudyd|cloudy.?server' }){throw 'Server service detected'}
 foreach($p in [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners()){
   if($p.Port -in @(19763,19764)){throw 'Private cloud listener detected'}
 }
 foreach($store in @('HKCU:','HKLM:')){
   $run=$store+'\Software\Microsoft\Windows\CurrentVersion\Run'
   if(Test-Path -LiteralPath $run){
    $key=Get-Item -LiteralPath $run
    foreach($name in $key.GetValueNames()){if(($name+' '+$key.GetValue($name)) -match 'cloudyd|cloudy.?server|cloudy.?music'){throw 'Unexpected startup item'}}
   }
 }
 if($env:CM_LINK){
   if(!(Test-Path -LiteralPath $env:CM_LINK -PathType Leaf)){throw 'Missing shortcut'}
   $s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:CM_LINK)
   if($s.TargetPath -ne $env:CM_TARGET -or $s.Arguments){throw 'Unexpected shortcut target'}
 }
 `)
	cmd.Env = append(os.Environ(), "CM_LINK="+link, "CM_TARGET="+target)
	if output, e := cmd.CombinedOutput(); e != nil {
		panic(fmt.Sprintf("guest inspection failed: %v %s", e, output))
	}
}

func launch(dir, root string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	id := fmt.Sprint(time.Now().UnixNano())
	sock := filepath.Join(root, "test.sock")
	cmd := hidden(ctx, filepath.Join(dir, player), "--hidden")
	cmd.Env = append(os.Environ(), "CLOUDY_MCP_PROFILE="+root, "CLOUDY_MCP_SESSION="+id, "CLOUDY_MCP_AUDIBLE=0", "CLOUDY_AUTOMATION_SOCKET="+sock, "CLOUDY_RESOURCES=", "CLOUDY_MUSIC_SOURCE_CREDENTIALS=")
	must(os.Mkdir(root, 0700))
	stdin, e := cmd.StdinPipe()
	must(e)
	must(cmd.Start())
	defer func() { stdin.Close(); must(cmd.Wait()) }()
	var conn net.Conn
	for range 240 {
		conn, e = net.DialTimeout("unix", sock, 100*time.Millisecond)
		if e == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	must(e)
	defer conn.Close()
	must(conn.SetDeadline(time.Now().Add(10 * time.Second)))
	must(json.NewEncoder(conn).Encode(map[string]string{"action": "hello"}))
	var hello struct {
		App struct {
			Isolated bool
			PID      int
		}
		State *struct{ Volume float64 }
	}
	must(json.NewDecoder(conn).Decode(&hello))
	require(hello.App.Isolated && hello.App.PID == cmd.Process.Pid && hello.State != nil && hello.State.Volume == 0, "player did not confirm isolation")
	inspectGuest("", "")
}

func exercise(log io.Writer) {
	files := inputFiles(inputs)
	fmt.Fprintln(log, "SHA256 setup", files[setup], "portable", files[portable])
	local := known(windows.FOLDERID_LocalAppData)
	roaming := known(windows.FOLDERID_RoamingAppData)
	require(strings.EqualFold(local, profile+`\AppData\Local`) && strings.EqualFold(roaming, profile+`\AppData\Roaming`), "profile redirection refused")
	programs, desktop := known(windows.FOLDERID_Programs), known(windows.FOLDERID_Desktop)
	shortcut := filepath.Join(programs, "Cloudy Music.lnk")
	userData := filepath.Join(roaming, "Cloudy Music")
	serverData := filepath.Join(local, "Cloudy Server")
	for _, root := range []string{programs, desktop, known(windows.FOLDERID_Startup)} {
		for _, name := range []string{"Cloudy Music.lnk", "Cloudy Server.lnk", "Cloudy-Server.lnk"} {
			require(absent(filepath.Join(root, name)), "existing shortcut")
		}
	}
	require(!entry() && absent(userData) && absent(serverData) && absent(filepath.Join(local, "Programs", "Cloudy Music")), "not a clean profile")
	inspectGuest("", "")
	// Unique guest-local paths. Never uninstall from a caller-supplied path.
	work, e := os.MkdirTemp(local, "cm-")
	must(e)
	install := filepath.Join(work, "安装 测试")
	unpack := filepath.Join(work, "便携 测试")
	must(os.Mkdir(unpack, 0700))
	portableCheck(inputs, unpack, files)
	checkTree(unpack, files)
	retained := retainedState{serverDir: serverData, portables: map[string]manifest{unpack: files}}
	previous := filepath.Join(inputs, previousFolder)
	upgrade := !absent(previous)
	require(upgrade == !absent(filepath.Join(inputs, revisionFile)), "incomplete upgrade staging")
	firstRoot, firstFiles := inputs, files
	firstVersion, targetVersion := "", ""
	if upgrade {
		firstRoot = previous
		firstFiles = inputFiles(previous)
		oldTree := filepath.Join(work, "上一版 便携")
		must(os.Mkdir(oldTree, 0700))
		portableCheck(previous, oldTree, firstFiles)
		old := inspectRelease(previous, oldTree, firstFiles)
		next := inspectRelease(inputs, unpack, files)
		describePair(log, old, next)
		retained.portables[oldTree] = firstFiles
		firstVersion, targetVersion = old.displayVersion(), next.displayVersion()
	}
	launch(unpack, filepath.Join(work, "p"))
	require(!entry() && absent(shortcut) && absent(userData) && absent(serverData), "portable launch left installation state")
	fmt.Fprintln(log, "PASS portable hashes, Chinese path, isolated muted hello, no registration or server")
	require(absent(install), "installation destination in use")
	runNSIS(filepath.Join(firstRoot, setup), install)
	verify := func(expected manifest, version string) {
		inspectRegistration(install, version)
		checkInstalled(install, expected)
		inspectGuest(shortcut, filepath.Join(install, player))
		require(absent(filepath.Join(desktop, "Cloudy Music.lnk")), "silent installation unexpectedly created a desktop shortcut")
		for _, root := range []string{programs, desktop, known(windows.FOLDERID_Startup)} {
			for _, name := range []string{"Cloudy Server.lnk", "Cloudy-Server.lnk"} {
				require(absent(filepath.Join(root, name)), "unexpected server shortcut")
			}
		}
		require(absent(serverData), "unexpected server data")
	}
	verify(firstFiles, firstVersion)
	launch(install, filepath.Join(work, "i"))
	fmt.Fprintln(log, "PASS silent install, expected HKCU entry, player-only Start shortcut, muted launch, no Server")
	must(os.Mkdir(userData, 0700))
	retained.markers = append(retained.markers, seedUserData(userData))
	if upgrade {
		// Recheck the old tree after its first run and immediately before
		// overwriting. Keep the existing same-build reinstall exercise too.
		verify(firstFiles, firstVersion)
		retained.check()
		fmt.Fprintln(log, "PASS previous installation matched previous manifest before upgrade")
		runNSIS(filepath.Join(inputs, setup), install)
		verify(files, targetVersion)
		retained.check()
		launch(install, filepath.Join(work, "u"))
		retained.markers = append(retained.markers, seedUpgradeData(userData))
		retained.check()
		fmt.Fprintln(log, "PASS upgrade matched target manifest, registration and muted launch; synthetic data retained")
	}
	runNSIS(filepath.Join(inputs, setup), install)
	verify(files, targetVersion)
	retained.check()
	fmt.Fprintf(log, "PASS before uninstall: same-build reinstall retained %d marker sets and %d portable trees; no Server data\n", len(retained.markers), len(retained.portables))
	uninstaller := filepath.Join(install, "Uninstall.exe")
	st, e := os.Lstat(uninstaller)
	must(e)
	require(st.Mode().IsRegular() && filepath.Dir(install) == work, "uninstaller outside test directory")
	runNSIS(uninstaller, "")
	// NSIS uses a temporary child. Wait for final directory removal too.
	end := time.Now().Add(60 * time.Second)
	for time.Now().Before(end) && (!absent(install) || entry() || !absent(shortcut)) {
		time.Sleep(250 * time.Millisecond)
	}
	require(absent(install) && !entry() && absent(shortcut), "uninstall did not finish")
	inspectGuest("", "")
	retained.check()
	fmt.Fprintf(log, "PASS uninstall removed install tree, registration and shortcut; %d marker sets and %d portable trees retained; no Server data\n", len(retained.markers), len(retained.portables))
}

func main() {
	if !guest() {
		fmt.Fprintln(os.Stderr, "Refused: use the dedicated fresh Windows Sandbox guest only.")
		os.Exit(2)
	}
	path := filepath.Join(known(windows.FOLDERID_Desktop), "Cloudy-install-report.txt")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	must(e)
	log := io.MultiWriter(os.Stdout, f)
	defer func() {
		if reason := recover(); reason != nil {
			fmt.Fprintln(log, "FAIL", reason)
			f.Close()
			os.Exit(1)
		}
		f.Close()
	}()
	fmt.Fprintln(log, time.Now().UTC().Format(time.RFC3339))
	exercise(log)
	fmt.Fprintln(log, "PASS guest acceptance")
}
