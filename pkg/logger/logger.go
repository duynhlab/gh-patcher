package logger

import (
	"sync"

	"go.uber.org/zap"
)

var (
	baseLogger *zap.Logger
	once       sync.Once
)

func getBaseLogger() *zap.Logger {
	once.Do(func() {
		var err error
		baseLogger, err = zap.NewDevelopment()
		if err != nil {
			panic(err)
		}
	})
	return baseLogger
}

type Logger struct {
	sugar *zap.SugaredLogger
}

func MustNamed(name string) *Logger {
	return &Logger{
		sugar: getBaseLogger().Named(name).Sugar(),
	}
}

func (l *Logger) Debugf(template string, args ...interface{}) {
	l.sugar.Debugf(template, args...)
}

func (l *Logger) Infof(template string, args ...interface{}) {
	l.sugar.Infof(template, args...)
}

func (l *Logger) Warnf(template string, args ...interface{}) {
	l.sugar.Warnf(template, args...)
}

func (l *Logger) Errorf(template string, args ...interface{}) {
	l.sugar.Errorf(template, args...)
}

// Unwrap returns the underlying *zap.SugaredLogger so callers can chain
// .Desugar() to get the raw *zap.Logger (used by fx event logger).
func (l *Logger) Unwrap() *zap.SugaredLogger {
	return l.sugar
}
