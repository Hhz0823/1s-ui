package core

import (
	"regexp"

	suiLog "github.com/Hhz0823/1s-ui/logger"
	"github.com/sagernet/sing-box/log"
)

var logColor = regexp.MustCompile("\\x1b\\[[0-9;]*m")

type panelLogWriter struct{ factory log.Factory }

func (p panelLogWriter) DisableColors() bool { return true }

func (p panelLogWriter) WriteMessage(level log.Level, message string) {
	if level > p.factory.Level() {
		return
	}
	label := "DEBUG"
	switch level {
	case log.LevelInfo:
		label = "INFO"
	case log.LevelWarn:
		label = "WARNING"
	case log.LevelPanic, log.LevelFatal, log.LevelError:
		label = "ERROR"
	}
	suiLog.Record(label, logColor.ReplaceAllString(message, ""))
}
