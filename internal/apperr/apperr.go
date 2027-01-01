// Package apperr defines coded, translatable errors.
//
// Every user-facing error carries a stable Code (for example "vault.locked"), an
// English default Message that may contain {name} placeholders, and optional
// Params that fill those placeholders. The frontend looks the code up in its
// locale dictionary and falls back to the English message when it has no entry,
// so Error() stays readable in logs, tests, CLIs and the agent HTTP API.
package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Error is a coded error. Create it with New or Wrap.
type Error struct {
	Code    string
	Message string
	Params  map[string]any
	Cause   error
}

// New returns a coded error. kv is an alternating list of param names and values:
//
//	apperr.New("vault.host_secret_missing", "no encrypted credentials found for host {id}", "id", hostID)
func New(code, message string, kv ...any) *Error {
	return &Error{Code: code, Message: message, Params: params(kv)}
}

// Wrap returns a coded error that keeps cause in the chain (errors.Is / errors.As work).
// Error() renders as "<message>: <cause>". A nil cause behaves like New.
func Wrap(cause error, code, message string, kv ...any) *Error {
	return &Error{Code: code, Message: message, Params: params(kv), Cause: cause}
}

func params(kv []any) map[string]any {
	if len(kv) == 0 {
		return nil
	}
	m := make(map[string]any, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			k = fmt.Sprint(kv[i])
		}
		m[k] = kv[i+1]
	}
	if len(kv)%2 == 1 {
		m["_extra"] = kv[len(kv)-1]
	}
	return m
}

var pluralRe = regexp.MustCompile(`\{(\w+)\|([^|{}]*)\|([^|{}]*)\}`)

// Render fills {name} placeholders in tmpl from p. A count can pick a word form
// with {name|one|other}, e.g. "{count} {count|item|items}" (same syntax as the frontend).
func Render(tmpl string, p map[string]any) string {
	if len(p) == 0 || !strings.Contains(tmpl, "{") {
		return tmpl
	}
	if strings.Contains(tmpl, "|") {
		tmpl = pluralRe.ReplaceAllStringFunc(tmpl, func(m string) string {
			g := pluralRe.FindStringSubmatch(m)
			if fmt.Sprint(p[g[1]]) == "1" {
				return g[2]
			}
			return g[3]
		})
	}
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys)*2)
	for _, k := range keys {
		pairs = append(pairs, "{"+k+"}", fmt.Sprint(p[k]))
	}
	return strings.NewReplacer(pairs...).Replace(tmpl)
}

func (e *Error) Error() string {
	msg := Render(e.Message, e.Params)
	if e.Cause != nil {
		return msg + ": " + e.Cause.Error()
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Cause }

// Payload is the JSON shape the frontend receives for a failed backend call.
type Payload struct {
	Code    string         `json:"code,omitempty"`
	Message string         `json:"message"`
	Params  map[string]any `json:"params,omitempty"`
	Cause   *Payload       `json:"cause,omitempty"`
}

// ToPayload converts any error chain into a Payload.
//
// Coded errors become nested payloads. Plain errors become a message-only payload;
// if a plain error wraps a coded one, the extra text in front of it is kept as the
// outer message so no context is lost.
func ToPayload(err error) *Payload {
	if err == nil {
		return nil
	}
	var ae *Error
	if e, ok := err.(*Error); ok {
		p := &Payload{Code: e.Code, Message: Render(e.Message, e.Params), Params: e.Params}
		if e.Cause != nil {
			p.Cause = ToPayload(e.Cause)
		}
		return p
	}
	if errors.As(err, &ae) {
		full := err.Error()
		inner := ae.Error()
		prefix := strings.TrimSuffix(strings.TrimSuffix(full, inner), ": ")
		if prefix != "" && prefix != full {
			return &Payload{Message: prefix, Cause: ToPayload(ae)}
		}
		return ToPayload(ae)
	}
	return &Payload{Message: err.Error()}
}

// Formatter plugs into options.App.ErrorFormatter so bound methods reject with a
// JSON-encoded Payload string. Wails v2.17+ wraps non-Error rejections with
// `new Error(message.error)` in its JS runtime; returning a struct/object causes
// JS to stringify it to "[object Object]" and discard the payload.
func Formatter(err error) any {
	p := ToPayload(err)
	if p == nil {
		return ""
	}
	b, merr := json.Marshal(p)
	if merr != nil {
		return p.Message
	}
	return string(b)
}
