package app

import (
	"github.com/Zapharaos/go-spit"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// Init initializes the application.
func Init(version, buildDate string) {
	setBuildInfo(version, buildDate)

	initializeConfig()

	loggerProduction := viper.GetBool("logger.production")
	initLogger(loggerProduction)
	initLoggerForSpit() // Initialize logger for go-spit

	zap.L().Info("Starting Sapik API", zap.String("version", version), zap.String("build_date", buildDate))
}

// initLoggerForSpit initializes the logger for go-spit using zap.
func initLoggerForSpit() {
	spitLogger := NewSpitZapLogger(zap.L())
	spit.SetLogger(spitLogger)
	spit.SetLogLevel(spit.LevelInfo)
}
