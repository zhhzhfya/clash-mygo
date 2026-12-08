//go:build !windows

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// meowBinary 是非 Windows 平台的内核可执行文件名。
const meowBinary = "meow"

// meowProcess 管理内置 meow 内核的生命周期（非 Windows 简化版）。
type meowProcess struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	started    bool
	configPath string
}

// meowRuntimeDir 定位内置 meow 运行目录：优先 exe 同目录（打包后），
// 再回退当前工作目录（go tool mygo dev 时）。
func meowRuntimeDir() string {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "runtime", "meow"))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "runtime", "meow"))
	}
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, meowBinary)); err == nil {
			return dir
		}
	}
	return ""
}

func portOpen(addr string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// listenerPID 返回监听 addr 对应端口的进程 PID（用 lsof）。
func listenerPID(addr string) (int, error) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 0, err
	}
	c := exec.Command("lsof", "-nP", "-iTCP:"+port, "-sTCP:LISTEN", "-t")
	out, err := c.Output()
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if pid, err := strconv.Atoi(strings.TrimSpace(line)); err == nil {
			return pid, nil
		}
	}
	return 0, fmt.Errorf("no listener found for %s", addr)
}

// processName 用 ps 查询 PID 对应的进程名。
func processName(pid int) (string, error) {
	c := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "comm=")
	out, err := c.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// takeOverMeowOnPort 若占用控制器端口的进程确实是 meow，则结束它以便用新配置重启。
func takeOverMeowOnPort(addr string) (bool, error) {
	pid, err := listenerPID(addr)
	if err != nil {
		return false, err
	}
	name, err := processName(pid)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(filepath.Base(name), meowBinary) {
		return false, nil
	}
	kill := exec.Command("kill", "-9", strconv.Itoa(pid))
	if err := kill.Run(); err != nil {
		return false, err
	}
	return true, nil
}

// ensureMeow 确保控制器可用：已有服务则复用，否则用指定 YAML 启动内置 meow。
func (p *meowProcess) ensureMeow(addr, configPath string) (string, error) {
	if portOpen(addr, 300*time.Millisecond) {
		return trf("status.connectedExisting", addr), nil
	}
	return p.start(addr, configPath)
}

// start 用指定配置档案启动内置 meow。
func (p *meowProcess) start(addr, configPath string) (string, error) {
	dir := meowRuntimeDir()
	if dir == "" {
		return "", fmt.Errorf("%s", tr("status.noexe"))
	}
	if configPath == "" {
		configPath = filepath.Join(dir, "config.yaml")
	}
	if !filepath.IsAbs(configPath) {
		configPath = filepath.Join(dir, configPath)
	}
	cmd := exec.Command(filepath.Join(dir, meowBinary), "-d", "meow", "-f", configPath)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("%s: %w", tr("status.startExeFail"), err)
	}

	p.mu.Lock()
	p.cmd, p.started, p.configPath = cmd, true, configPath
	p.mu.Unlock()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if portOpen(addr, 200*time.Millisecond) {
			return tr("status.startedBundled"), nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return "", fmt.Errorf("%s", trf("status.notReady", addr))
}

// ownsProcess 判断当前 meow 是否由本程序拉起。
func (p *meowProcess) ownsProcess() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.started
}

// switchConfig 切换到另一份配置档案并重启 meow。
func (p *meowProcess) switchConfig(addr, configPath string) (string, error) {
	p.mu.Lock()
	owned := p.started
	p.mu.Unlock()

	if owned {
		p.stop()
	} else if portOpen(addr, 300*time.Millisecond) {
		ok, err := takeOverMeowOnPort(addr)
		if err != nil || !ok {
			return "", fmt.Errorf("%s", tr("status.externalProfile"))
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && portOpen(addr, 100*time.Millisecond) {
		time.Sleep(100 * time.Millisecond)
	}
	return p.start(addr, configPath)
}

// stop 只结束由本程序拉起的 meow 进程。
func (p *meowProcess) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started && p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
		p.started = false
	}
	p.cmd = nil
	p.configPath = ""
}
