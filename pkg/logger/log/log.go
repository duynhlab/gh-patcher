package log

import (
	"time"

	"github.com/duynhlab/gh-patcher/pkg/logger"
)

var defaultLogger = logger.MustNamed("main")

// Infod returns a function that, when called (typically via defer), logs
// the elapsed time since Infod was invoked.
//
// Usage:
//
//	defer log.Infod()("operation name")
func Infod() func(string) {
	start := time.Now()
	return func(msg string) {
		defaultLogger.Infof("%s: %s", msg, time.Since(start))
	}
}
