package coolq

import (
	"runtime"
	"strconv"

	"github.com/tidwall/gjson"

	"github.com/KudouShinnyan/go-cqhttp/global"
	"github.com/KudouShinnyan/go-cqhttp/internal/base"
)

// CQGetVersion 获取版本信息 OneBotV12
//
// @route12(get_version)
func (bot *CQBot) CQGetVersion() global.MSG {
	return OK(global.MSG{
		"impl":            "go_cqhttp",
		"platform":        "qq",
		"version":         base.Version,
		"onebot_version":  12,
		"runtime_version": runtime.Version(),
		"runtime_os":      runtime.GOOS,
	})
}

// CQSendMessageV12 复用 V11 发送实现
//
// @route12(send_message)
// @rename(m->message)
func (bot *CQBot) CQSendMessageV12(groupID, userID, detailType string, m gjson.Result) global.MSG {
	switch detailType {
	case "group":
		id, err := strconv.ParseInt(groupID, 10, 64)
		if err != nil || id == 0 {
			return Failed(100, "BAD_PARAM", "invalid group_id")
		}
		return bot.CQSendGroupMessage(id, m, false)
	case "private":
		id, err := strconv.ParseInt(userID, 10, 64)
		if err != nil || id == 0 {
			return Failed(100, "BAD_PARAM", "invalid user_id")
		}
		return bot.CQSendPrivateMessage(id, 0, m, false)
	default:
		return Failed(100, "BAD_PARAM", "unsupported detail_type: "+detailType)
	}
}
