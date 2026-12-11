# 上游与同类项目跟踪清单

本仓库基于 `Mrs4s/go-cqhttp` **v1.2.0**（`5cbbcda2c22739553a9dfab0b8d796151fab21ba`）的独立衍生版。
上游最后一次代码提交为 2024-05-09（`a5923f1`），已停止维护。`master` 冻结该快照，`main` 为本版本源码。

## Mrs4s/go-cqhttp：v1.2.0 → master（`a5923f1`）

完整 diff 仅 6 文件、33 行增 26 行删，`.github/workflows/` 无变化。

| 提交 | 判定 |
|---|---|
| `b8d622b` #2494 `ConvertStringMessage` 的 `noReply` true→false | **已采用**：CQ 码字符串里的 `[CQ:reply]` 不再被静默丢弃 |
| `d25e320` #2503 版本文件读/解析失败打日志 | **采用思路、去掉 `os.Exit(0)`**：改成 WARN + 强制协议同步 + 重新加载 |
| `fcf79de` `-update-protocol` 写盘 | 本版本实现更完整（双源校验、备份、本次启动生效） |
| `e1a4293` ghproxy.com → mirror.ghproxy.com | **采用**：作协议同步与 `-update` 的第三源 |
| `getRemoteLatestProtocolVersion` 主源写法 | **采用**：主源直写 `raw.githubusercontent.com` CDN 零跳转，代理只套该直连 URL；原用 `github.com/…/raw/refs/heads/…` 会 302 且被 10s Timeout 整链掐断 |
| `12e0cb4` / `e06edd2` x/image、x/crypto 等 bump | **不跟**：`x/crypto 0.17` 修的是 SSH Terrapin，vendor 只编进 pbkdf2/ocsp，零实际收益 |
| 其余 lint 下划线、README | 零价值 |

实验分支（`onebot.v12`、`dev.ws`、`typeparam` 等）均为 2021–2023 旧代码基，diff 是删代码，无新功能。

## LagrangeDev/go-cqhttp（活跃 Fork）

最新 2026-06-18，30 条提交，`go.mod` 已换成 `LagrangeDev/LagrangeGo v0.1.5-…`。
**不 rebase、不换协议库**：换掉 MiraiGo 会冲掉 qsign 1.4.0 + 9.3.85 + 设备画像整套联动。

逐条核查后可移植的外围补丁为 **0 个**：`@全体成员` 修复与 `[CQ:face]` 实现本版本已更完整；
群成员数据 / 非好友被踢 Uin / 视频解析 / `set_group_reaction` / 签名逻辑 / 默认签名服务器
全部依赖 LagrangeGo 专有 API。`5e99276` 补的是 LagrangeGo 自己的签名白名单；
**复查 MiraiGo 确认其 `WhiteListCommands` 原本就含 `wtlogin.trans_emp`、`wtlogin.login` 等 9 个 wtlogin 命令**，
登录包本来就会请求签名，本版本不改 vendor。qsign 的 `/sign` 也不限制 cmd，任意命令透传 unidbg。

## MiraiGo（锁定 commit 之后的 3 个提交）

| 提交 | 判定 |
|---|---|
| `c025459` #342 补 `v.QUA = f.QUA` | **已采用**：`UpdateFromJson` 漏赋 QUA，本版本在加载协议 json 后补一行 |
| `ee8edcf` 新增 `PbMultiMediaElement`（含 RKey 字段） | 上游自己无使用点，仅记账，待有解析需求再做 |
| `54bdd87` waring→warning | 零价值 |

## 同类项目能力对照

判定标准：**vendor 内 MiraiGo 是否有对应协议方法**。有就包一层 API，没有就不提供空壳。

- **本版本已补齐**：`group_poke` / `friend_poke`、`set_online_status`、`get_custom_faces`、
  `qq_translate_en2zh`、`mark_*_as_read`；`CQSendMessageV12` 不再是占位。
- **本来就有、别重复造轮子**：`send_group_sign`、精华消息、群文件全套、`[CQ:poke]/[CQ:face]/[CQ:video]`、
  主动临时会话、群匿名禁言、群设置匿名、戳一戳 / 红包运气王 / 荣誉变更等事件。
- **物理给不了**（NTQQ trpc 栈，MiraiGo 是 2023 OIDB/JCE 栈）：`set_group_reaction`、群表情回应事件、
  `ArkShare*`、`get_robot_uin_range`、`get_rkey`、`set_friend_remark`、`set_group_remark`、
  `get_friend_msg_history`、AI 语音、内联键盘、WebUI。返回 `OK(nil)` 的假实现不是最优解。

## 对接生态

- **OneBot 11** 是事实标准：NoneBot2 / zhenxun_bot / Koishi / LangBot 均以此为稳定边界，默认路径零改动。
- **OneBot 12** 仍标候选标准，主流框架不做；本版本实现薄适配层供完整性，不替代 11。
- **Satori** 有真实对接方（LangBot、AstrBot、LLOneBot），本版本提供可插拔适配层。
- **Milky** 为 Lagrange V2 自研，生态未跟，不做。

完整决策记录见仓库外的工作记忆文档；本文件是对外精简版。

## Windows 图标

`winres/icon.png` / `icon16.png` 是唯一图标源，`winres/winres.json` 是资源描述。
构建期用 `go-winres v0.3.3` 生成 `rsrc_windows_*.syso`（已由 `.gitignore` 排除，不进仓），
`go build` 会自动链进 Windows exe。换图只需替换两个 png 并重新构建，无需提交任何二进制。

Termux deb 同理只有一份实现：`scripts/make_termux_debs.py` 同时被 `release.yml` 与本地构建调用，
用 `dpkg-deb --root-owner-group`（零额外工具，等效 fakeroot）+ `SOURCE_DATE_EPOCH` 固定时间戳，
因此 CI 与本地产物逐字节一致。

## 生成器修正

`cmd/api-generator/supported.go` 的 `genSupported` 原本把 `PathV12` 收集条件误写成 `PathV11`，
导致只有 `@route12`、没有 `@route11` 的动作（`get_version` / `send_message`）不会出现在
`supportedV12` 里。已改为判断 `PathV12`，`get_supported_actions` 不再靠适配层手工补名。
