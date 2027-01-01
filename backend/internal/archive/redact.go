package archive

import (
	"encoding/json"
	"regexp"
	"strings"
)

const redacted = "[REDACTED]"

var (
	skPattern = regexp.MustCompile(
		`(?i)\bsk-[a-z0-9_-]{6,}`,
	)

	bearerPattern = regexp.MustCompile(
		`(?i)\bBearer[ \t]+[a-z0-9._~+/=-]+`,
	)

	authPattern = regexp.MustCompile(
		`(?i)(\bauthorization[ \t]*:[ \t]*)[^\r\n",}]+`,
	)

	fieldPattern = regexp.MustCompile(
		`(?i)("(?:password|passwd|api[_-]?key|authorization|access[_-]?token|secret[_-]?key)"\s*:\s*)"(?:\\.|[^"\\])*"`,
	)

	plainFieldPattern = regexp.MustCompile(
		`(?i)(\b(?:password|passwd|api[_-]?key|access[_-]?token|secret[_-]?key)[ \t]*[=:][ \t]*)[^\s&,;}"']+`,
	)

	incompleteFieldPattern = regexp.MustCompile(
		`(?i)("(?:password|passwd|api[_-]?key|authorization|access[_-]?token|secret[_-]?key)"\s*:\s*)"(?:\\.|[^"\\])*$`,
	)
)

func sensitiveField(k string) bool {
	k = strings.ToLower(k)
	k = strings.ReplaceAll(k, "_", "")
	k = strings.ReplaceAll(k, "-", "")

	switch k {
	case "password", "passwd", "apikey", "authorization",
		"accesstoken", "secretkey":
		return true
	default:
		return false
	}
}

func redactText(s string) string {
	s = fieldPattern.ReplaceAllString(s, `${1}"[REDACTED]"`)
	s = incompleteFieldPattern.ReplaceAllString(s, `${1}"[REDACTED]"`)
	s = authPattern.ReplaceAllString(s, `${1}[REDACTED]`)
	s = plainFieldPattern.ReplaceAllString(s, `${1}[REDACTED]`)
	s = bearerPattern.ReplaceAllString(s, `Bearer [REDACTED]`)
	s = skPattern.ReplaceAllString(s, redacted)
	return s
}

func redactValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, value := range x {
			if sensitiveField(k) {
				x[k] = redacted
			} else {
				x[k] = redactValue(value)
			}
		}
		return x

	case []any:
		for i := range x {
			x[i] = redactValue(x[i])
		}
		return x

	case string:
		return redactText(x)

	default:
		return v
	}
}

func redactJSON(s string) string {
	if !json.Valid([]byte(s)) {
		return redactText(s)
	}

	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()

	var value any
	if err := dec.Decode(&value); err != nil {
		return redactText(s)
	}

	data, err := json.Marshal(redactValue(value))
	if err != nil {
		return redactText(s)
	}

	return string(data)
}

func Redact(s string) string {
	if s == "" {
		return ""
	}

	trimmed := strings.TrimSpace(s)

	if strings.HasPrefix(trimmed, "{") ||
		strings.HasPrefix(trimmed, "[") {
		return redactJSON(s)
	}

	// SSE：保留事件顺序、空行及 data 前缀。
	if strings.HasPrefix(trimmed, "data:") ||
		strings.HasPrefix(trimmed, "event:") ||
		strings.Contains(s, "\ndata:") {

		lines := strings.Split(s, "\n")

		for i, line := range lines {
			if !strings.HasPrefix(line, "data:") {
				lines[i] = redactText(line)
				continue
			}

			payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))

			if payload == "[DONE]" {
				continue
			}

			suffix := ""
			if strings.HasSuffix(line, "\r") {
				suffix = "\r"
			}

			lines[i] = "data: " + redactJSON(payload) + suffix
		}

		return strings.Join(lines, "\n")
	}

	return redactText(s)
}

func sanitizeRecord(r *Record) {
	r.Request = Redact(r.Request)
	r.Response = Redact(r.Response)
	r.Model = redactText(r.Model)
	r.RequestID = redactText(r.RequestID)
	r.Endpoint = redactText(r.Endpoint)
}
