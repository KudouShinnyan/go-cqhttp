package gocq

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Mrs4s/MiraiGo/client"
	log "github.com/sirupsen/logrus"
)

// 固定层以 qsign 1.4.0 的 properties9x 为唯一基准，所有实例一致。
// 退回 Android 10 / SDK 29 只需改 defaultRelease / defaultSDK。
const (
	deviceModel       = "23116PN5BC"
	deviceProduct     = "shennong"
	deviceBoard       = "pineapple"
	deviceBrand       = "Xiaomi"
	deviceBuildID     = "UKQ1.230804.001"
	deviceIncremental = "V816.0.9.0.UNBCNXM"
	deviceBaseBand    = "MPSS.DE.5.0-CN-Nov 21 2023-12:56:06,MPSS.DE.5.0-CN-Nov 21 2023-12:56:06"
	defaultRelease    = "14"
	defaultSDK        = 34
)

type osVersionFile struct {
	Incremental string `json:"incremental"`
	Release     string `json:"release"`
	Codename    string `json:"codename"`
	Sdk         uint32 `json:"sdk"`
}

// 与 MiraiGo 的 deviceFile 同形；多出的 qimei 字段本版本自行持久化，
// MiraiGo 的 json.Unmarshal 会忽略，因此文件仍兼容官方客户端。
type deviceFile struct {
	Display      string         `json:"display"`
	Product      string         `json:"product"`
	Device       string         `json:"device"`
	Board        string         `json:"board"`
	Model        string         `json:"model"`
	FingerPrint  string         `json:"finger_print"`
	BootId       string         `json:"boot_id"`
	ProcVersion  string         `json:"proc_version"`
	Protocol     int            `json:"protocol"`
	IMEI         string         `json:"imei"`
	Brand        string         `json:"brand"`
	Bootloader   string         `json:"bootloader"`
	BaseBand     string         `json:"base_band"`
	Version      *osVersionFile `json:"version"`
	SimInfo      string         `json:"sim_info"`
	OsType       string         `json:"os_type"`
	MacAddress   string         `json:"mac_address"`
	IpAddress    []int32        `json:"ip_address"`
	WifiBSSID    string         `json:"wifi_bssid"`
	WifiSSID     string         `json:"wifi_ssid"`
	ImsiMd5      string         `json:"imsi_md5"`
	AndroidId    string         `json:"android_id"`
	Apn          string         `json:"apn"`
	VendorName   string         `json:"vendor_name"`
	VendorOSName string         `json:"vendor_os_name"`
	QImei16      string         `json:"qimei16,omitempty"`
	QImei36      string         `json:"qimei36,omitempty"`
}

func mustRand(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

func randHex(n int) string { return hex.EncodeToString(mustRand(n)) }

func fingerprint() string {
	return fmt.Sprintf("Xiaomi/%s/%s:%s/%s/%s:user/release-keys",
		deviceProduct, deviceProduct, defaultRelease, deviceBuildID, deviceIncremental)
}

func procVersion() string {
	return fmt.Sprintf("Linux version 6.1.25-android%s-11-%s (android-build@build.miui.com)",
		defaultRelease, randHex(4))
}

// 真实厂商 OUI 段，均为单播全局地址，避开 VMware / VirtualBox 等虚拟化段。
var ouiPrefixes = []string{
	"F8:A9:D0", "64:CC:2E", "7C:1C:68", "0C:1D:AF",
	"AC:C1:EE", "3C:BD:D5", "D8:CB:8A", "A0:8B:CF",
}

func randomMac() string {
	p := ouiPrefixes[int(mustRand(1)[0])%len(ouiPrefixes)]
	b := mustRand(3)
	return fmt.Sprintf("%s:%02X:%02X:%02X", p, b[0], b[1], b[2])
}

// TAC 取中国 RBI(86) 的常见公开号段，避免 14 位全随机落到未分配段；
// 非逐台真机采集，只保证落在合理分配范围。
var tacPrefixes = []string{
	"86365206", "86131505", "86799100", "86516602",
	"86995102", "86228304", "86442402", "86872903",
}

func randomIMEI() string {
	tac := tacPrefixes[int(mustRand(1)[0])%len(tacPrefixes)]
	digits := make([]byte, 14)
	copy(digits, tac)
	for i := 8; i < 14; i++ {
		digits[i] = '0' + mustRand(1)[0]%10
	}
	sum := 0
	for i, c := range digits {
		d := int(c - '0')
		if i%2 == 1 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return fmt.Sprintf("%s%d", digits, (10-sum%10)%10)
}

func randomBootID() string {
	b := mustRand(16)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func randomSimInfo() string {
	list := []string{"CMCC", "China Unicom", "China Telecom", "CHINA MOBILE"}
	return list[int(mustRand(1)[0])%len(list)]
}

// applyFixedProfile 是所有设备实例的唯一画像入口：新生成与从文件恢复都走它，
// 保证已有 device.json 也会跟随常量回退，且不会被手改的残缺字段带偏。
func applyFixedProfile(d *client.DeviceInfo) {
	d.Display = []byte(deviceBuildID + " test-keys")
	d.Product = []byte(deviceProduct)
	d.Device = []byte(deviceProduct)
	d.Board = []byte(deviceBoard)
	d.Brand = []byte(deviceBrand)
	d.Model = []byte(deviceModel)
	d.Bootloader = []byte("unknown")
	d.FingerPrint = []byte(fingerprint())
	d.BaseBand = []byte(deviceBaseBand)
	d.OSType = []byte("android")
	d.APN = []byte("wifi")
	d.VendorName = []byte("MIUI")
	d.VendorOSName = []byte("Xiaomi")
	d.Version = &client.Version{
		Incremental: []byte(deviceIncremental),
		Release:     []byte(defaultRelease),
		CodeName:    []byte("REL"),
		SDK:         defaultSDK,
	}
}

// Guid 由 AndroidId + MacAddress 确定性派生；TgtgtKey 每次启动重生成。
// 不调用 MiraiGo 的 ReadJson，因此不会触发启动时的 qimei 联网请求。
func completeDevice(d *client.DeviceInfo) {
	h := md5.Sum(append(append([]byte{}, d.AndroidId...), d.MacAddress...))
	d.Guid = h[:]
	d.GenNewTgtgtKey()
}

func newDevice(protocol client.ClientProtocol, qimei16, qimei36 string) *client.DeviceInfo {
	ip := mustRand(4)
	ip[0] = 10
	d := &client.DeviceInfo{
		BootId:      []byte(randomBootID()),
		ProcVersion: []byte(procVersion()),
		SimInfo:     []byte(randomSimInfo()),
		MacAddress:  []byte(randomMac()),
		IpAddress:   ip,
		WifiBSSID:   []byte(randomMac()),
		WifiSSID:    []byte("Xiaomi_" + randHex(3)),
		IMSIMd5:     mustRand(16),
		IMEI:        randomIMEI(),
		AndroidId:   []byte(randHex(8)),
		QImei16:     qimei16,
		QImei36:     qimei36,
		Protocol:    protocol,
	}
	applyFixedProfile(d)
	completeDevice(d)
	return d
}

// pick 在文件字段缺失时生成一个随机值，残缺 device.json 也能完整启动。
func pick(s string, gen func() string) string {
	if s == "" {
		return gen()
	}
	return s
}

func buildDevice(f deviceFile) *client.DeviceInfo {
	ip := []byte{10, 0, 1, 3}
	if len(f.IpAddress) == 4 {
		ip = []byte{byte(f.IpAddress[0]), byte(f.IpAddress[1]), byte(f.IpAddress[2]), byte(f.IpAddress[3])}
	}
	imsi, _ := hex.DecodeString(f.ImsiMd5)
	if len(imsi) != 16 {
		imsi = mustRand(16)
	}
	d := &client.DeviceInfo{
		BootId:      []byte(pick(f.BootId, randomBootID)),
		ProcVersion: []byte(pick(f.ProcVersion, procVersion)),
		SimInfo:     []byte(pick(f.SimInfo, randomSimInfo)),
		MacAddress:  []byte(pick(f.MacAddress, randomMac)),
		IpAddress:   ip,
		WifiBSSID:   []byte(pick(f.WifiBSSID, randomMac)),
		WifiSSID:    []byte(pick(f.WifiSSID, func() string { return "Xiaomi_" + randHex(3) })),
		IMSIMd5:     imsi,
		IMEI:        pick(f.IMEI, randomIMEI),
		AndroidId:   []byte(pick(f.AndroidId, func() string { return randHex(8) })),
		QImei16:     f.QImei16,
		QImei36:     f.QImei36,
		Protocol:    normalizeProtocol(f.Protocol),
	}
	applyFixedProfile(d)
	completeDevice(d)
	return d
}

func saveDevice(d *client.DeviceInfo) {
	ip := []int32{10, 0, 1, 3}
	if len(d.IpAddress) >= 4 {
		ip = []int32{int32(d.IpAddress[0]), int32(d.IpAddress[1]), int32(d.IpAddress[2]), int32(d.IpAddress[3])}
	}
	f := deviceFile{
		Display:     string(d.Display),
		Product:     string(d.Product),
		Device:      string(d.Device),
		Board:       string(d.Board),
		Model:       string(d.Model),
		FingerPrint: string(d.FingerPrint),
		BootId:      string(d.BootId),
		ProcVersion: string(d.ProcVersion),
		Protocol:    int(d.Protocol),
		IMEI:        d.IMEI,
		Brand:       string(d.Brand),
		Bootloader:  string(d.Bootloader),
		BaseBand:    string(d.BaseBand),
		Version: &osVersionFile{
			Incremental: string(d.Version.Incremental),
			Release:     string(d.Version.Release),
			Codename:    string(d.Version.CodeName),
			Sdk:         d.Version.SDK,
		},
		SimInfo:      string(d.SimInfo),
		OsType:       string(d.OSType),
		MacAddress:   string(d.MacAddress),
		IpAddress:    ip,
		WifiBSSID:    string(d.WifiBSSID),
		WifiSSID:     string(d.WifiSSID),
		ImsiMd5:      hex.EncodeToString(d.IMSIMd5),
		AndroidId:    string(d.AndroidId),
		Apn:          string(d.APN),
		VendorName:   string(d.VendorName),
		VendorOSName: string(d.VendorOSName),
		QImei16:      d.QImei16,
		QImei36:      d.QImei36,
	}
	b, _ := json.MarshalIndent(f, "", "  ")
	_ = os.WriteFile("device.json", append(b, '\n'), 0o644)
}

func normalizeProtocol(p int) client.ClientProtocol {
	switch client.ClientProtocol(p) {
	case client.AndroidPhone, client.AndroidWatch, client.MacOS, client.QiDian, client.IPad, client.AndroidPad:
		return client.ClientProtocol(p)
	default:
		return client.AndroidPad
	}
}

func isLegacyDevice(f deviceFile) bool {
	for _, v := range []string{f.Product, f.Device, f.Board, f.Brand, f.Model, f.VendorOSName, f.FingerPrint, f.Display} {
		s := strings.ToLower(v)
		if strings.Contains(s, "mirai") || strings.Contains(s, "mamoe") {
			return true
		}
	}
	return false
}

func loadDevice() *client.DeviceInfo {
	raw, err := os.ReadFile("device.json")
	if err != nil || len(raw) == 0 {
		log.Warn("虚拟设备信息不存在, 将自动生成随机设备.")
		d := newDevice(client.AndroidPad, "", "")
		saveDevice(d)
		log.Info("已生成设备信息并保存到 device.json 文件.")
		return d
	}
	log.Info("将使用 device.json 内的设备信息运行Bot.")
	var f deviceFile
	if err := json.Unmarshal(raw, &f); err != nil {
		_ = os.WriteFile("device.json.bak", raw, 0o644)
		log.Warnf("加载设备信息失败: %v, 已备份并重新生成", err)
		d := newDevice(client.AndroidPad, "", "")
		saveDevice(d)
		return d
	}
	if isLegacyDevice(f) {
		_ = os.WriteFile("device.json.bak", raw, 0o644)
		backed := "device.json.bak"
		if token, e := os.ReadFile("session.token"); e == nil {
			_ = os.WriteFile("session.token.bak", token, 0o644)
			backed += " / session.token.bak"
		}
		log.Warnf("检测到旧 mirai 设备信息，已备份 %s，将生成新设备；下次登录可能需要重新验证，旧设备记录请在登录设备管理中删除", backed)
		// qimei 不随新设备 ID 继承，与全新生成路径一致。
		d := newDevice(normalizeProtocol(f.Protocol), "", "")
		saveDevice(d)
		return d
	}
	d := buildDevice(f)
	// 固定层可能被手改或来自旧版本，纠正后写回，保证文件与运行画像一致。
	saveDevice(d)
	return d
}
