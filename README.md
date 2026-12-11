# go-cqhttp 1.3.0

基于 [Mrs4s/go-cqhttp](https://github.com/Mrs4s/go-cqhttp) `v1.2.0`
（commit `5cbbcda2c22739553a9dfab0b8d796151fab21ba`）的独立衍生版。上游已停止维护，本分支不向上游合并。

- `master`：上游 v1.2.0 快照，冻结不动
- `main`：本版本源码，默认分支
- 协议 json 按 qsign 的 QQ 版本自动同步自 [qsign/protocol](https://github.com/KudouShinnyan/qsign/tree/protocol)

本版本做了：设备画像对齐 [qsign 1.4.0](https://github.com/KudouShinnyan/qsign/tree/source-1.4.0)（固定层统一、随机层落盘复用）、协议版本按 1/6 自动同步、
移除启动时的协议更新检查 / 更新检查 / 网络诊断与误导告警、签名链路若干可靠性修复、
QUA 与若干扩展 API。

通信协议：默认 OneBot 11（与 NoneBot / zhenxun_bot 等反向 WS 对接完全兼容）；
`http` / `ws` 配置加 `version: 12` 即切换 OneBot 12（JSON / MsgPack、元动作、元事件、HTTP Webhook）；
`servers` 里启用 `- satori:` 即开 Satori v1（正向 WS `/v1/events` + HTTP RPC `/v1/*`）。
三者共用同一套动作分发，不是三份实现。

`device.json` 首次生成后长期复用，换设备后第一次登录会重新提交一次签名实例，属正常行为。
登录能成功不代表不会被风控；强制下线、限制发言、冻结、扫脸属账号侧，签名服务与本程序均不解决。

## Termux 与 Linux 容器

`*_termux_*.deb` 是给**原生 Termux、在 Android 上直接跑**用的，装进 `$PREFIX`；
Linux 容器 / proot-distro 用对应架构的 Linux 包或可执行文件。

架构按 `dpkg --print-architecture` 选 `aarch64` / `arm` / `i686` / `x86_64`
（`i686` 需内核支持 32 位 x86）。`x86_64` 是 Termux 自己的架构名，标准 `dpkg-deb`
对下划线给出 warning，属已知限制，包本身完整；若仍被拒绝用 `--force-architecture`。

四档都是 `CGO_ENABLED=0` 静态 ELF，不依赖 glibc/bionic。Android 一般没有
`/etc/resolv.conf`，程序会读 `$PREFIX/etc/resolv.conf` 或 `net.dns1~4`；都没有就临时兜到
公共 DNS，建议设 `GO_CQHTTP_RESOLV_CONF`。运行数据全在当前工作目录，不写进 `$PREFIX`。

协议：AGPL-3.0，见 [LICENSE](LICENSE)。
