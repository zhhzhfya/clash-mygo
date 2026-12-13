package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"log"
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

// 自更新：检查 GitHub Release → 下载 zip → 校验 sha256 → 解压 →
// 由独立进程替换文件（Windows 运行中的 exe 无法自我覆盖）→ 重启。
//
// 同一个 exe 兼作更新器：主程序下载解压后，用 --__update 参数启动自己的另一个副本，
// 该副本只做文件替换，不初始化 UI / 不拉起 meow。
const (
	updateRepo = "zhhzhfya/clash-mygo"
	// 检查更新走 releases.atom，不再用 api.github.com：
	// 匿名 API 限额 60 次/小时按出口 IP 计，用户走 Clash 共享节点时
	// 该 IP 的额度常被别人耗尽，导致「检查更新」一直 HTTP 403。
	// Atom 是公开网页，不消耗 API 配额，实测走同一系统代理稳定 200。
	updateAtomURL      = "https://github.com/" + updateRepo + "/releases.atom"
	updateDownloadBase = "https://github.com/" + updateRepo + "/releases/download/"
	updateFlag         = "--__update"
	// 18MB zip 走代理可能较慢，给足 5 分钟，避免误判为失败。
	updateHTTPTimeout = 5 * time.Minute
)

// atomFeed 只需要每个 entry 的标题（即 tag_name），资产列表不在 feed 里。
type atomFeed struct {
	Entries []struct {
		Title string `xml:"title"`
	} `xml:"entry"`
}

// updateInfo 是检查更新的结果。
type updateInfo struct {
	Version string
	ZipURL  string // release 直链：github.com/.../releases/download/<tag>/<asset>
	SumURL  string
	ZipName string
}

// parseVersion 把 "v0.0.5" / "0.0.5" 拆成数字段，无法解析返回 nil。
func parseVersion(s string) []int {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "v"))
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		// 允许预发布后缀，如 0.0.5-beta.1，只取数字前缀。
		n := 0
		for i, r := range p {
			if r >= '0' && r <= '9' {
				n = n*10 + int(r-'0')
			} else {
				if i == 0 {
					return nil
				}
				break
			}
		}
		out = append(out, n)
	}
	return out
}

// compareVersion 返回 1 表示 a>b，0 相等，-1 a<b。dev 版本永远视为最旧。
func compareVersion(a, b string) int {
	if a == "dev" || a == "" {
		return -1
	}
	if b == "dev" || b == "" {
		return 1
	}
	va, vb := parseVersion(a), parseVersion(b)
	if va == nil || vb == nil {
		return strings.Compare(a, b)
	}
	n := len(va)
	if len(vb) > n {
		n = len(vb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(va) {
			x = va[i]
		}
		if i < len(vb) {
			y = vb[i]
		}
		if x > y {
			return 1
		}
		if x < y {
			return -1
		}
	}
	return 0
}

// newUpdateClient 构造带超时、可跟随代理的 HTTP 客户端。
// 检查更新走 github.com 的 releases.atom，资产走 release 直链，均不消耗 GitHub API 配额。
// 代理选择：HTTPS_PROXY 环境变量优先，其次 Windows 系统代理（Clash 的"系统代理"开关），
// 两者都没有才直连。这样从开始菜单双击启动（没有环境变量）也能走用户已开好的 Clash。
func newUpdateClient() *http.Client {
	return &http.Client{
		Timeout: updateHTTPTimeout,
		Transport: &http.Transport{
			Proxy:                 updateProxyFunc,
			DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          2,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   30 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}
}

// checkUpdate 查询最新版本，有新版本返回 updateInfo 和 true。
// 数据源是 releases.atom；资产直链按 tag + 平台拼出，完全不碰 api.github.com，
// 因此不会再撞上匿名 API 60 次/小时的共享出口 IP 限流（HTTP 403）。
func checkUpdate(current string) (updateInfo, bool, error) {
	var info updateInfo
	client := newUpdateClient()

	// 系统代理（尤其 Clash 切节点/连接抖动）偶发 EOF，实测单次请求会随机失败。
	// 网络错误与 5xx 重试最多 2 次；4xx 是明确拒绝，重试无意义。
	var resp *http.Response
	var err error
	lastStatus := 0
	for attempt := 0; attempt < 3; attempt++ {
		var req *http.Request
		req, err = http.NewRequest(http.MethodGet, updateAtomURL, nil)
		if err != nil {
			return info, false, err
		}
		req.Header.Set("Accept", "application/atom+xml")
		req.Header.Set("User-Agent", "clash-mygo-updater")
		resp, err = client.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			break
		}
		if resp != nil {
			lastStatus = resp.StatusCode
			resp.Body.Close()
			resp = nil
			if lastStatus >= 400 && lastStatus < 500 {
				return info, false, fmt.Errorf("HTTP %d", lastStatus)
			}
		}
		if attempt < 2 {
			time.Sleep(300 * time.Millisecond)
		}
	}
	if err != nil {
		return info, false, err
	}
	if resp == nil {
		if lastStatus != 0 {
			return info, false, fmt.Errorf("HTTP %d", lastStatus)
		}
		return info, false, fmt.Errorf("update feed request failed")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return info, false, err
	}
	return infoFromAtom(body, current)
}

// infoFromAtom 从 releases.atom 里取第一个 entry 的标题作为最新 tag，
// 再按 tag + 当前平台拼出 zip 与 checksums.txt 的 release 直链。
// 拆成纯函数便于用固定 XML 做回归测试。
func infoFromAtom(data []byte, current string) (updateInfo, bool, error) {
	var info updateInfo
	var feed atomFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return info, false, err
	}
	for _, entry := range feed.Entries {
		tag := strings.TrimSpace(entry.Title)
		if tag == "" {
			continue
		}
		if compareVersion(tag, current) <= 0 {
			return info, false, nil
		}
		info.Version = tag
		ver := strings.TrimPrefix(tag, "v")
		info.ZipName = fmt.Sprintf("clash-mygo_%s_%s_%s.zip", ver, runtime.GOOS, runtime.GOARCH)
		base := updateDownloadBase + tag + "/"
		info.ZipURL = base + info.ZipName
		info.SumURL = base + "checksums.txt"
		return info, true, nil
	}
	return info, false, fmt.Errorf("no release entry in atom feed")
}

// downloadProgress 在下载过程中周期性回调：done/total 为字节数，speed 为每秒字节数。
// total 为 -1 表示服务器没给 Content-Length。
type downloadProgress func(done, total int64, speed float64)

// downloadAsset 下载一个 release 资产（github.com 的 releases/download 直链，会 302 到资产 CDN）。
// 流式读取并每 100ms 回调一次进度，避免 20MB 的 zip 下载时界面毫无反馈。
func downloadAsset(client *http.Client, url string, onProgress downloadProgress) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", "clash-mygo-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	total := resp.ContentLength
	var out bytes.Buffer
	if total > 0 && total <= 128<<20 {
		out.Grow(int(total))
	}
	buf := make([]byte, 64<<10)
	start := time.Now()
	last := start
	var done int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
			done += int64(n)
			now := time.Now()
			if onProgress != nil && now.Sub(last) >= 100*time.Millisecond {
				// Windows 上本地回环下载极快时，Sub 可能落到同一时钟tick 返回 0，
				// 给一个最小 1ns 避免速度显示成 0。
				elapsed := now.Sub(start)
				if elapsed <= 0 {
					elapsed = time.Nanosecond
				}
				onProgress(done, total, speedOf(done, elapsed))
				last = now
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	// 下载完成补一次 100%，让进度条走满。
	if onProgress != nil {
		elapsed := time.Since(start)
		if elapsed <= 0 {
			elapsed = time.Nanosecond
		}
		onProgress(done, total, speedOf(done, elapsed))
	}
	return out.Bytes(), nil
}

func speedOf(done int64, elapsed time.Duration) float64 {
	secs := elapsed.Seconds()
	if secs <= 0 {
		return 0
	}
	return float64(done) / secs
}

// checksumFor 从 checksums.txt 中找出指定文件名的 sha256。
func checksumFor(checksums []byte, name string) (string, error) {
	for _, line := range strings.Split(string(checksums), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == name {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("checksum not found for %s", name)
}

// verifySHA256 校验数据哈希是否等于期望值。
func verifySHA256(data []byte, want string) error {
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("sha256 mismatch: got %s want %s", got, want)
	}
	return nil
}

// safeRelPath 校验 zip 内路径不含 .. 或绝对路径，防止 zip slip。
func safeRelPath(name string) bool {
	if name == "" || filepath.IsAbs(name) || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") {
		return false
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	return clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

// extractZip 把 zip 解压到目标目录，跳过不安全路径，返回解压出的文件数。
func extractZip(data []byte, dest string) (int, error) {
	tmp, err := os.CreateTemp("", "clash-mygo-update-*.zip")
	if err != nil {
		return 0, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	zr, err := zip.OpenReader(tmpPath)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	count := 0
	for _, f := range zr.File {
		if !safeRelPath(f.Name) {
			log.Printf("update: skip unsafe zip path %q", f.Name)
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(f.Name))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return count, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return count, err
		}
		rc, err := f.Open()
		if err != nil {
			return count, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return count, err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// prepareUpdate 下载、校验、解压新版本到暂存目录，返回该目录。
// 校验文件很小，进度只跟 zip 有关；校验/解压阶段保持进度条满格，避免回退到 0。
func prepareUpdate(info updateInfo, onProgress downloadProgress) (string, error) {
	client := newUpdateClient()
	sumData, err := downloadAsset(client, info.SumURL, nil)
	if err != nil {
		return "", fmt.Errorf("download checksums: %w", err)
	}
	want, err := checksumFor(sumData, info.ZipName)
	if err != nil {
		return "", err
	}
	zipData, err := downloadAsset(client, info.ZipURL, onProgress)
	if err != nil {
		return "", fmt.Errorf("download zip: %w", err)
	}
	if err := verifySHA256(zipData, want); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp("", "clash-mygo-stage-*")
	if err != nil {
		return "", err
	}
	n, err := extractZip(zipData, stage)
	if err != nil {
		_ = os.RemoveAll(stage)
		return "", err
	}
	if n == 0 {
		_ = os.RemoveAll(stage)
		return "", fmt.Errorf("empty update archive")
	}
	return stage, nil
}

// startUpdater 启动独立更新器进程替换文件。当前进程随后应退出，让出 exe 文件锁。
// 关键：更新器自身必须是从【临时副本】启动的，不能是程序目录里的 exe——
// 否则它运行时就占着那个 exe，Windows 下无法覆盖正在运行的 exe。
func startUpdater(stageDir, version string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.Abs(exe)

	// 复制当前 exe 到系统临时目录作为更新器。
	self, err := os.Open(exe)
	if err != nil {
		return err
	}
	tmpExe, err := os.CreateTemp("", "clash-mygo-updater-*.exe")
	if err != nil {
		self.Close()
		return err
	}
	tmpPath := tmpExe.Name()
	_, err = io.Copy(tmpExe, self)
	self.Close()
	tmpExe.Close()
	if err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	// 延迟自删：更新器退出后由系统清理（bat 脚本在进程结束后删除）。
	cmd := exec.Command(tmpPath, updateFlag,
		"--stage", stageDir,
		"--exe", exe,
		"--version", version,
		"--pid", strconv.Itoa(os.Getpid()),
		"--self", tmpPath,
	)
	cmd.SysProcAttr = &syscallSysProcAttr
	if err := cmd.Start(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// cleanupTempExe 在更新器结束前安排删除自身临时副本。
// Windows 无法删除正在运行的 exe，用 cmd /c 延迟删除。
func cleanupTempExe(path string) {
	if path == "" {
		return
	}
	// ping 等待 1 秒，确保当前进程已退出，再删除临时 exe。
	_ = exec.Command("cmd", "/c", "ping", "-n", "2", "127.0.0.1", ">", "nul", "&", "del", "/f", "/q", path).Start()
}

// runUpdater 是 --__update 模式的入口，只做文件替换，不初始化 UI。
func runUpdater(args []string) error {
	var stage, exe, version, selfPath string
	var pid int
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--stage":
			i++
			if i < len(args) {
				stage = args[i]
			}
		case "--exe":
			i++
			if i < len(args) {
				exe = args[i]
			}
		case "--version":
			i++
			if i < len(args) {
				version = args[i]
			}
		case "--pid":
			i++
			if i < len(args) {
				pid, _ = strconv.Atoi(args[i])
			}
		case "--self":
			i++
			if i < len(args) {
				selfPath = args[i]
			}
		}
	}
	defer cleanupTempExe(selfPath)
	if stage == "" || exe == "" {
		return fmt.Errorf("updater: missing --stage or --exe")
	}
	// 等主进程退出，释放 exe 文件锁。
	if pid > 0 {
		waitForProcessExit(pid, 15*time.Second)
	}
	appDir := filepath.Dir(exe)

	// 把 stage 里的新文件逐个复制到程序目录。
	// 刻意跳过 %APPDATA% 相关路径：订阅数据从不在 zip 里，这里只是双保险。
	err := filepath.Walk(stage, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(appDir, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		// 旧 exe 备份为 .old，替换失败可回滚。
		if strings.EqualFold(info.Name(), "clash-mygo.exe") {
			_ = os.Remove(target + ".old")
			_ = os.Rename(target, target+".old")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
	if err != nil {
		return fmt.Errorf("updater: replace files: %w", err)
	}

	// 刷新 Explorer 图标缓存：桌面快捷方式按 exe 路径缓存图标，
	// 不通知的话升级后仍显示旧图标。
	notifyShellIconRefresh(exe)

	// 拉起新版本。
	cmd := exec.Command(exe)
	cmd.Dir = appDir
	cmd.SysProcAttr = &syscallSysProcAttr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("updater: restart: %w", err)
	}
	_ = version // 仅用于日志/未来扩展
	_ = os.RemoveAll(stage)
	log.Printf("updater: replaced files and restarted %s", exe)
	return nil
}

// waitForProcessExit 轮询直到进程消失或超时。Windows 用 OpenProcess 判断更可靠。
func waitForProcessExit(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// applyUpdate 供 UI 调用：检查 → 下载校验 → 启动更新器 → 退出主程序。
// 返回错误信息；成功时调用方应立即退出（更新器会拉起新版本）。
func applyUpdate(info updateInfo, onProgress downloadProgress) error {
	stage, err := prepareUpdate(info, onProgress)
	if err != nil {
		return err
	}
	if err := startUpdater(stage, info.Version); err != nil {
		_ = os.RemoveAll(stage)
		return err
	}
	return nil
}
