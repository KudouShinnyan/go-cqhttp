//go:build !linux

package gocq

// 非 Linux 平台（Windows / macOS 等）不存在 Android/Termux 的 resolv.conf 缺失问题。
func initTermuxDNS() {}
