package requestlog

import (
	"encoding/json"
	"regexp"
	"time"
)

const Redacted = "[REDACTED]"

var secretKey = regexp.MustCompile(`(?i)pass(word|wd|phrase)?|token|secret|authorization|cookie|api[_-]?key|private[_-]?key|credential|dsn|database[_-]?url`)
var credentials = regexp.MustCompile(`(?i)(postgres(ql)?://|[a-z][a-z0-9+.-]*://[^/[:space:]]+@|bearer[[:space:]]+|basic[[:space:]]+|(?:password|passwd|token|secret|api[_-]?key)[[:space:]]*[:=])`)

func SensitiveKey(key string) bool { return secretKey.MatchString(key) }

// Drop the entire string when it contains credentials; a partial URI or quoted
// password can span several words.
func Text(s string) string {
	if credentials.MatchString(s) {
		return Redacted
	}
	return s
}

func SafeValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		clean := make(map[string]any, len(x))
		for k, value := range x {
			if SensitiveKey(k) {
				clean[k] = Redacted
			} else {
				clean[k] = SafeValue(value)
			}
		}
		return clean
	case []string:
		clean := make([]string, len(x))
		for i, s := range x {
			clean[i] = Text(s)
		}
		return clean
	case []any:
		clean := make([]any, len(x))
		for i, value := range x {
			clean[i] = SafeValue(value)
		}
		return clean
	case string:
		return Text(x)
	case []byte:
		return "[binary]"
	case nil, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, json.Number, time.Time:
		return v
	default:
		return "[value omitted]"
	}
}

// SQL referencing credentials can contain both literals and positional secret arguments.
func SensitiveSQL(sql string) bool {
	return SensitiveKey(sql) || Text(sql) == Redacted
}
