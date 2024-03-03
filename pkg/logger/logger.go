package logger

import (
	"os"

	"github.com/sirupsen/logrus"
)

var GlobalLogger *logrus.Logger

func initDefaultLogger() {
	if GlobalLogger == nil {
		log := logrus.New()
		log.SetFormatter(&logrus.TextFormatter{
			DisableColors: false,
			FullTimestamp: true,
		})

		log.SetOutput(os.Stdout)
		log.SetLevel(logrus.WarnLevel)

		GlobalLogger = log
	}
}

func Info(msg string) {
	initDefaultLogger()
	GlobalLogger.Infof("%s\n", msg)
}

func Warning(msg string) {
	initDefaultLogger()
	GlobalLogger.Warnf("%s\n", msg)
}

func Error(msg string) {
	initDefaultLogger()
	GlobalLogger.Errorf("%s\n", msg)
}

func Fatal(msg string) {
	initDefaultLogger()
	GlobalLogger.Fatalf("%s\n", msg)
}
