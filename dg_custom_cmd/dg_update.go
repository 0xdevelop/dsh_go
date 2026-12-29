package dg_custom_cmd

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_desktop"
	"github.com/0xdevelop/dsh_go/dg_config"
)

const dgUpdateAPI = "https://api.github.com/repos/0xdevelop/dsh_go/releases/latest"

type dgReleaseAsset struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

type dgReleaseInfo struct {
	TagName string           `json:"tag_name"`
	Assets  []dgReleaseAsset `json:"assets"`
}

func dgUpdateAction(args []string, app *dg_config.ExtendApp) error {
	assumeYes, err := dgParseYes(args, "update [-y]")
	if err != nil {
		return err
	}
	return dgRunUpdate(assumeYes, app)
}

func dgRollbackAction(args []string, app *dg_config.ExtendApp) error {
	assumeYes, backup, err := dgParseRollback(args)
	if err != nil {
		return err
	}
	return dgRunRollback(assumeYes, backup, app)
}

func dgParseYes(args []string, usage string) (bool, error) {
	assumeYes := false
	for _, arg := range args {
		switch arg {
		case "-y", "--yes":
			assumeYes = true
		case "-h", "--help":
			return false, fmt.Errorf("usage: %s %s", dg_config.ProjectName, usage)
		default:
			return false, fmt.Errorf("unexpected argument %s", arg)
		}
	}
	return assumeYes, nil
}

func dgParseRollback(args []string) (bool, string, error) {
	assumeYes := false
	backup := ""
	for _, arg := range args {
		switch arg {
		case "-y", "--yes":
			assumeYes = true
		case "-h", "--help":
			return false, "", fmt.Errorf("usage: %s rollback [-y] [backup-file-name]", dg_config.ProjectName)
		default:
			if strings.HasPrefix(arg, "-") || backup != "" {
				return false, "", fmt.Errorf("unexpected argument %s", arg)
			}
			backup = arg
		}
	}
	return assumeYes, backup, nil
}

func dgConfirm(assumeYes bool, prompt string) error {
	if assumeYes {
		return nil
	}
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return fmt.Errorf("no terminal for confirm; pass -y to skip")
	}
	fmt.Printf("%s [yes/no]: ", prompt)
	var answer string
	if _, err = fmt.Scanln(&answer); err != nil && err != io.EOF {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "yes", "y":
		return nil
	default:
		return fmt.Errorf("cancelled")
	}
}

func dgExecutablePath(app *dg_config.ExtendApp) (string, error) {
	if runtime.GOOS != "linux" {
		return "", fmt.Errorf("update 只用于 Linux 的 ZIP 安装；macOS 用 Homebrew，Windows 用 WinGet，Ubuntu 软件包用 APT")
	}
	if app != nil && app.AppRunAsDir != "" {
		path := filepath.Join(app.AppRunAsDir, app.AppName)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			if app.AppRunAsDir == "/"+app.AppName && exec.Command("/usr/bin/dpkg-query", "--search", path).Run() == nil {
				return "", fmt.Errorf("%s 由 dpkg 管理，请使用 APT 升级或回退", path)
			}
			return path, nil
		}
	}
	return os.Executable()
}

func dgRunUpdate(assumeYes bool, app *dg_config.ExtendApp) error {
	exe, err := dgExecutablePath(app)
	if err != nil {
		return err
	}
	info, err := dgFetchLatest()
	if err != nil {
		return err
	}
	fmt.Printf("current version: %s\nlatest version: %s\n", app.Version, info.TagName)
	if strings.TrimSpace(app.Version) == strings.TrimSpace(info.TagName) {
		fmt.Println("already latest; nothing to do")
		return nil
	}
	variant := "server"
	if dg_ability_desktop.DGAvailable() {
		variant = "desktop"
	}
	asset := fmt.Sprintf("%s_linux_%s_%s_release_%s.zip", app.AppName, runtime.GOARCH, variant, info.TagName)
	digest, err := dgAssetDigest(info, asset)
	if err != nil {
		return err
	}
	if err = dgConfirm(assumeYes, fmt.Sprintf("update %s %s -> %s", app.AppName, app.Version, info.TagName)); err != nil {
		return err
	}
	appDir := filepath.Dir(exe)
	unlock, err := dgAcquireUpdateLock(appDir, app.AppName)
	if err != nil {
		return err
	}
	defer unlock()
	cache := filepath.Join(appDir, "tmp", "online-update")
	if err = os.MkdirAll(cache, 0755); err != nil {
		return err
	}
	zipPath := filepath.Join(cache, asset)
	candidate := filepath.Join(cache, app.AppName+".new")
	defer os.Remove(zipPath)
	defer os.Remove(zipPath + ".part")
	defer os.Remove(candidate)
	url := fmt.Sprintf("https://github.com/0xdevelop/dsh_go/releases/download/%s/%s", info.TagName, asset)
	fmt.Printf("download %s\n", url)
	if err = dgDownload(url, zipPath); err != nil {
		return err
	}
	if err = dgVerifySHA256(zipPath, digest); err != nil {
		return fmt.Errorf("%w (install dir unchanged)", err)
	}
	_ = os.Remove(candidate)
	if err = dgExtractFile(zipPath, app.AppName, candidate); err != nil {
		return err
	}
	backup := dgBackupPath(appDir, app.AppName)
	if err = dgCopyFile(exe, backup, 0755); err != nil {
		return err
	}
	if err = dgReplaceExecutable(candidate, exe); err != nil {
		if restoreErr := dgReplaceExecutable(backup, exe); restoreErr != nil {
			return fmt.Errorf("replace binary failed: %v; restore failed: %w", err, restoreErr)
		}
		return fmt.Errorf("replace binary failed, restored backup: %w", err)
	}
	if err = dgRestartIfService(app.AppName); err != nil {
		if restoreErr := dgReplaceExecutable(backup, exe); restoreErr != nil {
			return fmt.Errorf("restart failed: %v; restore failed: %w", err, restoreErr)
		}
		if restartErr := dgRestartIfService(app.AppName); restartErr != nil {
			return fmt.Errorf("restart failed, restored backup, restart after restore failed: %v; %w", err, restartErr)
		}
		return fmt.Errorf("restart failed, restored backup: %w", err)
	}
	fmt.Printf("update done: %s -> %s; backup %s\n", app.Version, info.TagName, filepath.Base(backup))
	return nil
}

func dgRunRollback(assumeYes bool, backupName string, app *dg_config.ExtendApp) error {
	exe, err := dgExecutablePath(app)
	if err != nil {
		return err
	}
	appDir := filepath.Dir(exe)
	unlock, err := dgAcquireUpdateLock(appDir, app.AppName)
	if err != nil {
		return err
	}
	defer unlock()
	source := ""
	if backupName != "" {
		source, err = dgBackupFile(appDir, app.AppName, backupName)
		if err != nil {
			return err
		}
	} else {
		source, err = dgNewestBackup(appDir, app.AppName)
		if err != nil {
			return err
		}
	}
	if err = dgConfirm(assumeYes, fmt.Sprintf("rollback %s using %s", app.AppName, filepath.Base(source))); err != nil {
		return err
	}
	safety := dgBackupPath(appDir, app.AppName)
	if err = dgCopyFile(exe, safety, 0755); err != nil {
		return err
	}
	if err = dgReplaceExecutable(source, exe); err != nil {
		if restoreErr := dgReplaceExecutable(safety, exe); restoreErr != nil {
			return fmt.Errorf("rollback binary failed: %v; restore failed: %w", err, restoreErr)
		}
		return fmt.Errorf("rollback binary failed, kept current via %s: %w", filepath.Base(safety), err)
	}
	if err = dgRestartIfService(app.AppName); err != nil {
		if restoreErr := dgReplaceExecutable(safety, exe); restoreErr != nil {
			return fmt.Errorf("restart failed: %v; restore failed: %w", err, restoreErr)
		}
		if restartErr := dgRestartIfService(app.AppName); restartErr != nil {
			return fmt.Errorf("restart failed, restored previous binary, restart after restore failed: %v; %w", err, restartErr)
		}
		return fmt.Errorf("restart failed, restored previous binary: %w", err)
	}
	fmt.Printf("rollback done using %s\n", filepath.Base(source))
	return nil
}

func dgFetchLatest() (*dgReleaseInfo, error) {
	req, err := http.NewRequest(http.MethodGet, dgUpdateAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("latest release HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var info dgReleaseInfo
	if err = json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, err
	}
	if strings.TrimSpace(info.TagName) == "" {
		return nil, fmt.Errorf("latest release missing tag_name")
	}
	return &info, nil
}

func dgAssetDigest(info *dgReleaseInfo, asset string) (string, error) {
	for _, item := range info.Assets {
		if item.Name != asset {
			continue
		}
		digest := strings.TrimSpace(item.Digest)
		if digest == "" {
			return "", fmt.Errorf("asset %s has no digest", asset)
		}
		return digest, nil
	}
	return "", fmt.Errorf("asset %s not listed in latest release", asset)
}

func dgDownload(url, dest string) error {
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download HTTP %d", resp.StatusCode)
	}
	part := dest + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(part)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(part)
		return closeErr
	}
	if err = os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return err
	}
	return nil
}

func dgVerifySHA256(path, digest string) error {
	want := strings.ToLower(strings.TrimSpace(digest))
	want = strings.TrimPrefix(want, "sha256:")
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err = io.Copy(sum, file); err != nil {
		return err
	}
	got := hex.EncodeToString(sum.Sum(nil))
	if got != want {
		return fmt.Errorf("sha256 mismatch")
	}
	return nil
}

func dgExtractFile(zipPath, wantName, destPath string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, file := range reader.File {
		if filepath.Base(file.Name) != wantName || file.FileInfo().IsDir() {
			continue
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
		if err != nil {
			src.Close()
			return err
		}
		_, copyErr := io.Copy(out, src)
		src.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	return fmt.Errorf("package has no file named exactly %q", wantName)
}

func dgBackupPath(dir, appName string) string {
	stamp := time.Now().UTC().Format("2006-01-02_15-04-05")
	path := filepath.Join(dir, appName+".bak_"+stamp)
	if _, err := os.Stat(path); err == nil {
		return fmt.Sprintf("%s_%d", path, time.Now().UnixNano())
	}
	return path
}

func dgBackupNamePattern(appName string) *regexp.Regexp {
	return regexp.MustCompile("^" + regexp.QuoteMeta(appName) + `\.bak_[0-9]{4}-[0-9]{2}-[0-9]{2}_[0-9]{2}-[0-9]{2}-[0-9]{2}(_[0-9]+)?$`)
}

func dgBackupFile(dir, appName, name string) (string, error) {
	if filepath.Base(name) != name || !dgBackupNamePattern(appName).MatchString(name) {
		return "", fmt.Errorf("backup name must be %s.bak_<UTC time>", appName)
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("backup not found: %s", path)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("backup is not a regular file: %s", path)
	}
	return path, nil
}

func dgNewestBackup(dir, appName string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(dir, appName+".bak_*"))
	if err != nil {
		return "", err
	}
	newest := ""
	for _, match := range matches {
		if _, err = dgBackupFile(dir, appName, filepath.Base(match)); err != nil {
			continue
		}
		if newest == "" || filepath.Base(match) > filepath.Base(newest) {
			newest = match
		}
	}
	if newest == "" {
		return "", fmt.Errorf("no backup matching %s.bak_* in %s", appName, dir)
	}
	return newest, nil
}

func dgAcquireUpdateLock(dir, appName string) (func(), error) {
	path := filepath.Join(dir, "."+appName+".update.lock")
	for attempt := 0; attempt < 2; attempt++ {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err == nil {
			_, writeErr := fmt.Fprintf(file, "%d\n", os.Getpid())
			closeErr := file.Close()
			if writeErr != nil {
				_ = os.Remove(path)
				return nil, writeErr
			}
			if closeErr != nil {
				_ = os.Remove(path)
				return nil, closeErr
			}
			return func() { _ = os.Remove(path) }, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("another update or rollback is running")
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if convErr != nil || pid <= 0 || dgProcessAlive(pid) {
			return nil, fmt.Errorf("another update or rollback is running")
		}
		_ = os.Remove(path)
	}
	return nil, fmt.Errorf("another update or rollback is running")
}

func dgProcessAlive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}

func dgCopyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func dgReplaceExecutable(candidate, dest string) error {
	tmp := dest + ".new"
	_ = os.Remove(tmp)
	if err := dgCopyFile(candidate, tmp, 0755); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func dgRestartIfService(appName string) error {
	if exec.Command("systemctl", "is-active", "--quiet", appName+".service").Run() != nil {
		fmt.Println("service is not active; restart the process yourself")
		return nil
	}
	cmd := exec.Command("systemctl", "restart", appName+".service")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl restart: %w", err)
	}
	return nil
}

func dgHelp() {
	fmt.Printf(`%s commands:
  version              显示版本
  seed --config PATH   用户表为空时创建初始账户
  update [-y]          升级 Linux ZIP 安装
  rollback [-y] [bak]  回退 Linux ZIP 安装
  help                 显示本说明
`, dg_config.ProjectName)
}
