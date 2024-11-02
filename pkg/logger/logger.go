package logger

import (
	"os"
	"sync"

	"github.com/sirupsen/logrus"
)

var (
	globalLogger *logrus.Logger
	once         sync.Once
)

// initLogger initializes the global logger with default settings.
func initLogger() {
	once.Do(func() {
		log := logrus.New()
		log.SetFormatter(&logrus.TextFormatter{
			DisableColors: false,
			FullTimestamp: true,
		})

		log.SetOutput(os.Stdout)
		log.SetLevel(logrus.WarnLevel)

		globalLogger = log
	})
}

// Info logs an informational message.
func Infof(format string, args ...interface{}) {
	initLogger()
	globalLogger.Infof(format, args...)
}

// Warning logs a warning message.
func Warnf(format string, args ...interface{}) {
	initLogger()
	globalLogger.Warnf(format, args...)
}

// Error logs an error message.
func Errorf(format string, args ...interface{}) {
	initLogger()
	globalLogger.Errorf(format, args...)
}

// Debug logs a debug message.
func Debugf(format string, args ...interface{}) {
	initLogger()
	globalLogger.Debugf(format, args...)
}

// SetLogLevel sets the logging level.
func SetLogLevel(level logrus.Level) {
	initLogger()
	globalLogger.SetLevel(level)
}
