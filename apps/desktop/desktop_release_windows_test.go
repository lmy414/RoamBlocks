package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func TestDesktopReleaseWithLoopbackService(t *testing.T) {
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not available")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(key)
	cmd := exec.CommandContext(ctx, "node", filepath.Join("..", "..", "services", "mio", "cli.mjs"), t.TempDir())
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	ports := make(chan int, 1)
	go func() {
		defer close(ports)
		s := bufio.NewScanner(stdout)
		for s.Scan() {
			if p, ok := strings.CutPrefix(s.Text(), "Mio 127.0.0.1:"); ok {
				port, _ := strconv.Atoi(strings.TrimSpace(p))
				ports <- port
				return
			}
		}
	}()
	var port int
	select {
	case port = <-ports:
	case <-ctx.Done():
	}
	if port == 0 {
		t.Fatal("隔离服务未监听")
	}
	rpc, err := miosvc.New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer rpc.Close()
	if reason := desktopReleaseServiceBlock(ctx, rpc); reason != "" {
		t.Fatalf("空闲服务没有通过守卫：%s", reason)
	}
	var message liveMessage
	if err := rpc.Call(ctx, "message.send", "", map[string]any{"sessionId": "main", "text": "合成的排队消息"}, miosvc.NewKey(), &message); err != nil {
		t.Fatal(err)
	}
	if reason := desktopReleaseServiceBlock(ctx, rpc); !strings.Contains(reason, "有对话正在处理") {
		t.Fatalf("未拦截实际服务队列：%s", reason)
	}
	if err := rpc.Call(ctx, "message.stop", "", map[string]any{"sessionId": "main", "id": message.ID, "revision": message.Revision}, miosvc.NewKey(), nil); err != nil {
		t.Fatal(err)
	}
	if reason := desktopReleaseServiceBlock(ctx, rpc); reason != "" {
		t.Fatalf("停止后未解除重启限制：%s", reason)
	}
}
