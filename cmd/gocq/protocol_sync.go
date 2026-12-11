package gocq

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Mrs4s/MiraiGo/client"
	log "github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"

	"github.com/KudouShinnyan/go-cqhttp/global"
	"github.com/KudouShinnyan/go-cqhttp/internal/base"
	"github.com/KudouShinnyan/go-cqhttp/internal/download"
)

const protocolRepo = "KudouShinnyan/qsign"

func majorVersion(s string) string {
	parts := strings.Split(s, ".")
	if len(parts) >= 3 {
		return strings.Join(parts[:3], ".")
	}
	return s
}

func protocolFile(protocol int) (local, remote, label string, ok bool) {
	switch protocol {
	case int(client.AndroidPhone):
		return "1.json", "android_phone.json", "Android Phone", true
	case int(client.AndroidPad):
		return "6.json", "android_pad.json", "Android Pad", true
	default:
		return "", "", "", false
	}
}

func protocolURL(source, version, remote string) string {
	cdn := fmt.Sprintf("https://raw.githubusercontent.com/%s/protocol/%s/%s", protocolRepo, version, remote)
	switch source {
	case "gitee":
		return fmt.Sprintf("https://gitee.com/%s/raw/protocol/%s/%s", protocolRepo, version, remote)
	case "ghproxy":
		return "https://mirror.ghproxy.com/" + cdn
	default:
		return cdn
	}
}

func validProtocolJSON(raw []byte, protocol int, qsignVersion string) bool {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || b[0] != '{' || !json.Valid(b) {
		return false
	}
	for _, k := range []string{
		"apk_id", "app_id", "sub_app_id", "app_key", "sort_version_name",
		"build_time", "apk_sign", "sdk_version", "sso_version",
		"misc_bitmap", "main_sig_map", "sub_sig_map", "qua", "protocol_type",
	} {
		if !gjson.GetBytes(b, k).Exists() {
			return false
		}
	}
	if int(gjson.GetBytes(b, "protocol_type").Int()) != protocol {
		return false
	}
	if majorVersion(gjson.GetBytes(b, "sort_version_name").String()) != qsignVersion {
		return false
	}
	qua := gjson.GetBytes(b, "qua").String()
	if qua == "" || !strings.Contains(qua, qsignVersion) {
		return false
	}
	return true
}

func fetchProtocol(version, remote string, wantProtocol int) ([]byte, string) {
	for _, source := range []string{"gitee", "github", "ghproxy"} {
		u := protocolURL(source, version, remote)
		timeout := 10 * time.Second
		if source == "ghproxy" {
			timeout = 5 * time.Second
		}
		b, err := download.Request{URL: u}.WithTimeout(timeout).Bytes()
		if err != nil {
			log.Debugf("协议源 %v 不可用: %v", source, err)
			continue
		}
		if !validProtocolJSON(b, wantProtocol, version) {
			log.Warnf("协议源 %v 返回内容校验未通过，跳过", source)
			continue
		}
		return bytes.TrimSpace(b), source
	}
	return nil, ""
}

// 单服务器时 ss.get() 不经探测，这里补一次根路径 GET 以取得 qsign 版本。
func ensureQsignRoot() {
	if len(qsignRoot()) > 0 || len(base.SignServers) == 0 {
		return
	}
	u := strings.TrimSuffix(base.SignServers[0].URL, "/")
	if len(u) < 4 {
		return
	}
	if b, err := probeSignServer(u); err == nil {
		setQsignRoot(b)
	}
}

// syncProtocol 以 qsign 上报的 QQ 版本为基准，确保 1.json / 6.json 与之配套。
// 复用启动时的 qsign 可用性 GET；须在读取本地版本 json 之前调用。
func syncProtocol(force bool) {
	ensureQsignRoot()
	protocol := int(device.Protocol)
	local, remote, label, ok := protocolFile(protocol)
	if !ok {
		log.Infof("协议类型 %v 不在自动同步范围，沿用本地版本文件", protocol)
		return
	}
	versionFile := path.Join(global.VersionsPath, local)
	current, err := os.ReadFile(versionFile)
	currentMajor := ""
	if err == nil {
		currentMajor = majorVersion(gjson.GetBytes(current, "sort_version_name").String())
	}

	root := qsignRoot()
	qsignVersion := majorVersion(gjson.GetBytes(root, "data.protocol.version").String())
	qsignQua := gjson.GetBytes(root, "data.protocol.qua").String()
	if qsignVersion == "" {
		// qsign 不可达时按本地版本重拉，不让 -update-protocol 变成空钥匙。
		if force && currentMajor != "" {
			qsignVersion = currentMajor
			log.Warnf("签名服务器不可达, -update-protocol 按本地版本 %s 重新拉取", qsignVersion)
		} else {
			log.Warnf("未能从签名服务器获取 QQ 版本, 沿用本地 %s (%s), 可手动放置或 -update-protocol", local, currentMajor)
			return
		}
	}

	status := fmt.Sprintf("协议 %s (%s, %s)", qsignVersion, label, local)
	if qsignQua != "" {
		status += " · qua=" + qsignQua
	}
	status += " · "
	if !force && err == nil && currentMajor == qsignVersion {
		log.Info(status + "本地已是对应版本, 无需同步")
		return
	}

	b, source := fetchProtocol(qsignVersion, remote, protocol)
	if b == nil {
		log.Warnf("协议同步失败, 沿用本地 %s (%s), 可手动放置或 -update-protocol", local, currentMajor)
		return
	}
	if err == nil && strings.TrimSpace(string(current)) == strings.TrimSpace(string(b)) {
		log.Info(status + "远端内容与本地一致, 跳过写盘")
		return
	}
	if err == nil {
		_ = os.WriteFile(versionFile+".bak", current, 0o644)
	}
	_ = os.MkdirAll(global.VersionsPath, 0o755)
	if err := os.WriteFile(versionFile, b, 0o644); err != nil {
		log.Warnf("协议文件写入失败: %v, 沿用本地 %s", err, local)
		return
	}
	log.Infof("%s来源 %s 同步成功, 本次启动生效", status, source)
}
