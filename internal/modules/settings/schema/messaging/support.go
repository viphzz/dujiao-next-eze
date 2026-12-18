package settingsmessaging

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	settingsvalue "github.com/dujiao-next/internal/modules/settings/schema/value"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

const (
	SupportOnlineModeSchedule     = "schedule"
	SupportOnlineModeForceOnline  = "force_online"
	SupportOnlineModeForceOffline = "force_offline"

	supportWelcomeMaxRunes = 200
)

var (
	ErrSupportConfigInvalid = errors.New("support config invalid")
	supportHHMMPattern      = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)
	beijingFixedZone        = time.FixedZone("CST", 8*3600)
)

// SupportConfig 描述在线客服工作时间、并发排队及超时终止配置。
type SupportConfig struct {
	Enabled               bool   `json:"enabled"`
	OnlineMode            string `json:"online_mode"`
	RestStartTime         string `json:"rest_start_time"`
	RestEndTime           string `json:"rest_end_time"`
	EstimatedReplyMinutes int    `json:"estimated_reply_minutes"`
	MaxConcurrentSessions int    `json:"max_concurrent_sessions"`
	NoReplyTimeoutMinutes int    `json:"no_reply_timeout_minutes"`
	WelcomeMessage        string `json:"welcome_message"`
}

// DefaultSupportConfig 返回默认客服配置。
func DefaultSupportConfig() SupportConfig {
	return SupportConfig{
		Enabled:               true,
		OnlineMode:            SupportOnlineModeSchedule,
		RestStartTime:         "00:00",
		RestEndTime:           "09:00",
		EstimatedReplyMinutes: 5,
		MaxConcurrentSessions: 3,
		NoReplyTimeoutMinutes: 15,
		WelcomeMessage:        "您好，请问有什么可以帮您？",
	}
}

// NormalizeSupportConfig 归一化并兜底合法范围。
func NormalizeSupportConfig(cfg SupportConfig) SupportConfig {
	def := DefaultSupportConfig()
	mode := strings.ToLower(strings.TrimSpace(cfg.OnlineMode))
	switch mode {
	case SupportOnlineModeSchedule, SupportOnlineModeForceOnline, SupportOnlineModeForceOffline:
		cfg.OnlineMode = mode
	default:
		cfg.OnlineMode = def.OnlineMode
	}

	if !supportHHMMPattern.MatchString(strings.TrimSpace(cfg.RestStartTime)) {
		cfg.RestStartTime = def.RestStartTime
	} else {
		cfg.RestStartTime = strings.TrimSpace(cfg.RestStartTime)
	}
	if !supportHHMMPattern.MatchString(strings.TrimSpace(cfg.RestEndTime)) {
		cfg.RestEndTime = def.RestEndTime
	} else {
		cfg.RestEndTime = strings.TrimSpace(cfg.RestEndTime)
	}

	if cfg.EstimatedReplyMinutes < 1 {
		cfg.EstimatedReplyMinutes = def.EstimatedReplyMinutes
	} else if cfg.EstimatedReplyMinutes > 120 {
		cfg.EstimatedReplyMinutes = 120
	}

	if cfg.MaxConcurrentSessions < 1 {
		cfg.MaxConcurrentSessions = def.MaxConcurrentSessions
	} else if cfg.MaxConcurrentSessions > 50 {
		cfg.MaxConcurrentSessions = 50
	}

	if cfg.NoReplyTimeoutMinutes < 1 {
		cfg.NoReplyTimeoutMinutes = def.NoReplyTimeoutMinutes
	} else if cfg.NoReplyTimeoutMinutes > 180 {
		cfg.NoReplyTimeoutMinutes = 180
	}

	welcome := sanitizeSupportPlainText(cfg.WelcomeMessage, supportWelcomeMaxRunes)
	if welcome == "" {
		welcome = def.WelcomeMessage
	}
	cfg.WelcomeMessage = welcome
	return cfg
}

// ValidateSupportConfig 校验客服配置合法性。
func ValidateSupportConfig(cfg SupportConfig) error {
	mode := strings.ToLower(strings.TrimSpace(cfg.OnlineMode))
	if mode != "" &&
		mode != SupportOnlineModeSchedule &&
		mode != SupportOnlineModeForceOnline &&
		mode != SupportOnlineModeForceOffline {
		return fmt.Errorf("%w: 在线模式不合法", ErrSupportConfigInvalid)
	}
	if strings.TrimSpace(cfg.RestStartTime) != "" && !supportHHMMPattern.MatchString(strings.TrimSpace(cfg.RestStartTime)) {
		return fmt.Errorf("%w: 休息开始时间格式需为 HH:MM", ErrSupportConfigInvalid)
	}
	if strings.TrimSpace(cfg.RestEndTime) != "" && !supportHHMMPattern.MatchString(strings.TrimSpace(cfg.RestEndTime)) {
		return fmt.Errorf("%w: 休息结束时间格式需为 HH:MM", ErrSupportConfigInvalid)
	}
	if cfg.EstimatedReplyMinutes < 1 || cfg.EstimatedReplyMinutes > 120 {
		return fmt.Errorf("%w: 预计回复分钟数需在 1-120 之间", ErrSupportConfigInvalid)
	}
	if cfg.MaxConcurrentSessions < 1 || cfg.MaxConcurrentSessions > 50 {
		return fmt.Errorf("%w: 最大同时咨询人数需在 1-50 之间", ErrSupportConfigInvalid)
	}
	if cfg.NoReplyTimeoutMinutes < 1 || cfg.NoReplyTimeoutMinutes > 180 {
		return fmt.Errorf("%w: 未回复自动终止分钟数需在 1-180 之间", ErrSupportConfigInvalid)
	}
	return nil
}

// DecodeSupportConfig 从持久化 JSON 解码客服配置。
func DecodeSupportConfig(raw jsonmap.JSON, fallback SupportConfig) SupportConfig {
	next := NormalizeSupportConfig(fallback)
	if raw == nil {
		return next
	}
	next.Enabled = settingsvalue.ReadBool(raw, "enabled", next.Enabled)
	next.OnlineMode = settingsvalue.ReadString(raw, "online_mode", next.OnlineMode)
	next.RestStartTime = settingsvalue.ReadString(raw, "rest_start_time", next.RestStartTime)
	next.RestEndTime = settingsvalue.ReadString(raw, "rest_end_time", next.RestEndTime)
	next.EstimatedReplyMinutes = settingsvalue.ReadInt(raw, "estimated_reply_minutes", next.EstimatedReplyMinutes)
	next.MaxConcurrentSessions = settingsvalue.ReadInt(raw, "max_concurrent_sessions", next.MaxConcurrentSessions)
	next.NoReplyTimeoutMinutes = settingsvalue.ReadInt(raw, "no_reply_timeout_minutes", next.NoReplyTimeoutMinutes)
	next.WelcomeMessage = settingsvalue.ReadString(raw, "welcome_message", next.WelcomeMessage)
	return NormalizeSupportConfig(next)
}

// SupportConfigToMap 将客服配置转为持久化 map。
func SupportConfigToMap(cfg SupportConfig) map[string]interface{} {
	normalized := NormalizeSupportConfig(cfg)
	return map[string]interface{}{
		"enabled":                  normalized.Enabled,
		"online_mode":              normalized.OnlineMode,
		"rest_start_time":          normalized.RestStartTime,
		"rest_end_time":            normalized.RestEndTime,
		"estimated_reply_minutes":  normalized.EstimatedReplyMinutes,
		"max_concurrent_sessions":  normalized.MaxConcurrentSessions,
		"no_reply_timeout_minutes": normalized.NoReplyTimeoutMinutes,
		"welcome_message":          normalized.WelcomeMessage,
	}
}

// NormalizeSupportConfigJSON 供 setting registry 归一化使用。
func NormalizeSupportConfigJSON(raw jsonmap.JSON) jsonmap.JSON {
	return jsonmap.JSON(SupportConfigToMap(DecodeSupportConfig(raw, DefaultSupportConfig())))
}

// IsInRestWindow 按北京时间判断给定时刻是否处于客服休息时间段内。
// 当 RestStartTime == RestEndTime 时视为全天不休息。
func (c SupportConfig) IsInRestWindow(now time.Time) bool {
	startMin, ok1 := parseHHMMMinutes(c.RestStartTime)
	endMin, ok2 := parseHHMMMinutes(c.RestEndTime)
	if !ok1 || !ok2 || startMin == endMin {
		return false
	}
	bj := now.In(beijingFixedZone)
	curMin := bj.Hour()*60 + bj.Minute()
	if startMin < endMin {
		return curMin >= startMin && curMin < endMin
	}
	// 跨午夜区间，例如 23:00 - 09:00
	return curMin >= startMin || curMin < endMin
}

func parseHHMMMinutes(hhmm string) (int, bool) {
	m := supportHHMMPattern.FindStringSubmatch(strings.TrimSpace(hhmm))
	if len(m) != 3 {
		return 0, false
	}
	h, err1 := strconv.Atoi(m[1])
	minVal, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return h*60 + minVal, true
}

func sanitizeSupportPlainText(input string, maxRunes int) string {
	var b strings.Builder
	for _, r := range input {
		if r == '\r' || r == '\t' {
			b.WriteRune(' ')
			continue
		}
		if r == '\n' {
			b.WriteRune('\n')
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if maxRunes > 0 && utf8.RuneCountInString(cleaned) > maxRunes {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:maxRunes]))
	}
	return cleaned
}
