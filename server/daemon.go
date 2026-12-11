package server

// daemon 目前仅实现 -d 后台运行；其余生命周期操作走 HTTP API。

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/KudouShinnyan/go-cqhttp/global"

	log "github.com/sirupsen/logrus"
)

// Daemon go-cqhttp server 的 daemon的实现函数
func Daemon() {
	args := os.Args[1:]

	execArgs := make([]string, 0)

	l := len(args)
	for i := 0; i < l; i++ {
		if strings.Index(args[i], "-d") == 0 {
			continue
		}

		execArgs = append(execArgs, args[i])
	}

	ex, _ := os.Executable()
	p, _ := filepath.Abs(ex)
	proc := exec.Command(p, execArgs...)
	err := proc.Start()
	if err != nil {
		panic(err)
	}

	log.Info("[PID] ", proc.Process.Pid)
	// pid写入到pid文件中，方便后续stop的时候kill
	pidErr := savePid("go-cqhttp.pid", strconv.FormatInt(int64(proc.Process.Pid), 10))
	if pidErr != nil {
		log.Errorf("save pid file error: %v", pidErr)
	}

	os.Exit(0)
}

// savePid 保存pid到文件中，便于后续restart/stop的时候kill pid用。
func savePid(path string, data string) error {
	return global.WriteAllText(path, data)
}
