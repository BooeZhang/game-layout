package log

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Level 日志级别
type Level string

const (
	LevelTrace Level = "trace"
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
	LevelFatal Level = "fatal"
	LevelPanic Level = "panic"
)

// Config 日志配置
type Config struct {
	Level      Level  `json:"level" yaml:"level"`             // 日志级别
	Format     string `json:"format" yaml:"format"`           // 输出格式: json, console
	Output     string `json:"output" yaml:"output"`           // 输出目标: stdout, stderr, file
	Filename   string `json:"filename" yaml:"filename"`       // 文件路径 (output=file时使用)
	MaxSize    int    `json:"max_size" yaml:"max_size"`       // 单个日志文件最大大小(MB)
	MaxBackups int    `json:"max_backups" yaml:"max_backups"` // 保留的旧日志文件数量
	MaxAge     int    `json:"max_age" yaml:"max_age"`         // 日志文件保留天数
	Compress   bool   `json:"compress" yaml:"compress"`       // 是否压缩旧日志文件
	LocalTime  bool   `json:"local_time" yaml:"local_time"`   // 是否使用本地时间
	Caller     bool   `json:"caller" yaml:"caller"`           // 是否显示调用者信息
	Stack      bool   `json:"stack" yaml:"stack"`             // 是否显示堆栈信息
}

// DefaultConfig 默认配置
func DefaultConfig() *Config {
	return &Config{
		Level:      LevelInfo,
		Format:     "console",
		Output:     "stdout",
		MaxSize:    100,
		MaxBackups: 3,
		MaxAge:     7,
		Compress:   true,
		LocalTime:  true,
		Caller:     true,
		Stack:      false,
	}
}

// Logger 封装的日志器
type Logger struct {
	logger zerolog.Logger
	config *Config
}

var (
	// Default 默认日志器实例
	Default *Logger
)

func init() {
	// 初始化默认日志器
	Default = New(DefaultConfig())
}

// New 创建新的日志器
func New(config *Config) *Logger {
	if config == nil {
		config = DefaultConfig()
	}

	// 设置时间格式
	if config.LocalTime {
		zerolog.TimeFieldFormat = "2006-01-02 15:04:05"
	} else {
		zerolog.TimeFieldFormat = time.RFC3339
	}

	// 创建输出写入器
	var output io.Writer
	switch strings.ToLower(config.Output) {
	case "stdout":
		output = os.Stdout
	case "stderr":
		output = os.Stderr
	case "file":
		if config.Filename == "" {
			config.Filename = "app.log"
		}
		// 确保日志目录存在
		if dir := filepath.Dir(config.Filename); dir != "." {
			os.MkdirAll(dir, 0755)
		}

		// 创建或打开日志文件
		file, err := os.OpenFile(config.Filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			// 如果文件创建失败，回退到标准输出
			output = os.Stdout
		} else {
			output = file
		}
	default:
		output = os.Stdout
	}

	// 设置输出格式
	if strings.ToLower(config.Format) == "console" {
		output = zerolog.ConsoleWriter{
			Out:        output,
			TimeFormat: "2006-01-02 15:04:05",
			NoColor:    config.Output == "file", // 文件输出时禁用颜色
		}
	}

	// 创建 zerolog 实例
	logger := zerolog.New(output).With().Timestamp()

	// 添加调用者信息
	if config.Caller {
		logger = logger.Caller()
	}

	// 设置日志级别
	level := parseLevel(config.Level)
	zlogger := logger.Logger().Level(level)

	return &Logger{
		logger: zlogger,
		config: config,
	}
}

// parseLevel 解析日志级别
func parseLevel(level Level) zerolog.Level {
	switch strings.ToLower(string(level)) {
	case "trace":
		return zerolog.TraceLevel
	case "debug":
		return zerolog.DebugLevel
	case "info":
		return zerolog.InfoLevel
	case "warn", "warning":
		return zerolog.WarnLevel
	case "error":
		return zerolog.ErrorLevel
	case "fatal":
		return zerolog.FatalLevel
	case "panic":
		return zerolog.PanicLevel
	default:
		return zerolog.InfoLevel
	}
}

// SetLevel 设置日志级别
func (l *Logger) SetLevel(level Level) {
	l.config.Level = level
	l.logger = l.logger.Level(parseLevel(level))
}

// GetLevel 获取当前日志级别
func (l *Logger) GetLevel() Level {
	return l.config.Level
}

// 便捷方法

func (l *Logger) Trace() *zerolog.Event {
	return l.logger.Trace()
}

func (l *Logger) Debug() *zerolog.Event {
	return l.logger.Debug()
}

func (l *Logger) Info() *zerolog.Event {
	return l.logger.Info()
}

func (l *Logger) Warn() *zerolog.Event {
	return l.logger.Warn()
}

func (l *Logger) Error() *zerolog.Event {
	return l.logger.Error()
}

func (l *Logger) Fatal() *zerolog.Event {
	return l.logger.Fatal()
}

func (l *Logger) Panic() *zerolog.Event {
	return l.logger.Panic()
}

// WithFields 添加字段
func (l *Logger) WithFields(fields map[string]interface{}) *Logger {
	ctx := l.logger.With()
	for k, v := range fields {
		ctx = ctx.Interface(k, v)
	}
	return &Logger{
		logger: ctx.Logger(),
		config: l.config,
	}
}

// WithField 添加单个字段
func (l *Logger) WithField(key string, value interface{}) *Logger {
	return &Logger{
		logger: l.logger.With().Interface(key, value).Logger(),
		config: l.config,
	}
}

// WithError 添加错误字段
func (l *Logger) WithError(err error) *Logger {
	return &Logger{
		logger: l.logger.With().Err(err).Logger(),
		config: l.config,
	}
}

// 全局便捷函数

func Trace() *zerolog.Event {
	return Default.Trace()
}

func Debug() *zerolog.Event {
	return Default.Debug()
}

func Info() *zerolog.Event {
	return Default.Info()
}

func Warn() *zerolog.Event {
	return Default.Warn()
}

func Error() *zerolog.Event {
	return Default.Error()
}

func Fatal() *zerolog.Event {
	return Default.Fatal()
}

func Panic() *zerolog.Event {
	return Default.Panic()
}

func WithFields(fields map[string]interface{}) *Logger {
	return Default.WithFields(fields)
}

func WithField(key string, value interface{}) *Logger {
	return Default.WithField(key, value)
}

func WithError(err error) *Logger {
	return Default.WithError(err)
}

// Setup 全局初始化日志器
func Setup(config *Config) {
	Default = New(config)
	// 同时设置 zerolog 的全局日志器
	log.Logger = Default.logger
}

// SetLevel 设置全局日志级别
func SetLevel(level Level) {
	Default.SetLevel(level)
}

// GetLevel 获取全局日志级别
func GetLevel() Level {
	return Default.GetLevel()
}
