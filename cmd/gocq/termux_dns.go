//go:build linux

package gocq

import (
	"bufio"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	log "github.com/sirupsen/logrus"
)

const termuxPrefix = "/data/data/com.termux/files/usr"

// Android 通常没有 /etc/resolv.conf，Go 纯 resolver 会退回 127.0.0.1:53 导致域名全挂。
// 仅在标准路径缺失时把 Termux / Android 的 nameserver 装进默认 resolver；
// 普通 Linux 直接返回。可手动指定 GO_CQHTTP_RESOLV_CONF。
var systemResolvConf = "/etc/resolv.conf"

// 所有来源都拿不到时的最后兜底，国内公共 DNS 优先。
var publicDNS = []string{"223.5.5.5:53", "119.29.29.29:53", "8.8.8.8:53"}

func initTermuxDNS() {
	if _, err := os.Stat(systemResolvConf); err == nil {
		return
	}
	servers, source := collectNameservers()
	if source == "" {
		log.Warnf("未找到可用的 DNS 配置, 临时使用公共 DNS: %v; 建议设置 GO_CQHTTP_RESOLV_CONF", servers)
	} else {
		log.Infof("未找到 %s, 使用 %s 的 DNS: %v", systemResolvConf, source, servers)
	}

	var seq uint64
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			s := servers[int(atomic.AddUint64(&seq, 1)-1)%len(servers)]
			d := net.Dialer{Timeout: 5 * time.Second}
			return d.DialContext(ctx, network, s)
		},
	}
}

// collectNameservers 返回可用 nameserver 及其来源；全部找不到时返回公共 DNS、来源为空。
func collectNameservers() ([]string, string) {
	var candidates []string
	if p := os.Getenv("GO_CQHTTP_RESOLV_CONF"); p != "" {
		candidates = append(candidates, p)
	}
	if p := os.Getenv("PREFIX"); p != "" {
		candidates = append(candidates, filepath.Join(p, "etc", "resolv.conf"))
	}
	candidates = append(candidates,
		filepath.Join(termuxPrefix, "etc", "resolv.conf"),
		"/system/etc/resolv.conf",
	)
	for _, f := range candidates {
		if ss := readNameservers(f); len(ss) > 0 {
			return ss, f
		}
	}
	if ss := androidDNSProps(); len(ss) > 0 {
		return ss, "Android 系统属性"
	}
	return publicDNS, ""
}

// readNameservers 按 resolv.conf(5) 取 nameserver 行，返回可直接 dial 的 host:port。
func readNameservers(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(strings.TrimSpace(sc.Text()))
		if len(fields) < 2 || fields[0] != "nameserver" || net.ParseIP(fields[1]) == nil {
			continue
		}
		out = append(out, net.JoinHostPort(fields[1], "53"))
	}
	return out
}

// androidDNSProps 兜底读 Android 的 net.dns1~4 系统属性。
func androidDNSProps() []string {
	var out []string
	for _, key := range []string{"net.dns1", "net.dns2", "net.dns3", "net.dns4"} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		b, err := exec.CommandContext(ctx, "/system/bin/getprop", key).Output()
		cancel()
		if err != nil {
			continue
		}
		ip := strings.TrimSpace(string(b))
		if net.ParseIP(ip) != nil {
			out = append(out, net.JoinHostPort(ip, "53"))
		}
	}
	return out
}
