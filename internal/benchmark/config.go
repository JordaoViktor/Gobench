package benchmark

import (
	"fmt"
	"strings"
	"time"

	"gobench/internal/target"
)

const (
	MinRequests      = 1
	MaxRequests      = 1000
	DefaultRequests  = 100
	MinConcurrency   = 1
	MaxConcurrency   = 20
	DefaultConcur    = 10
	MinTimeoutMs     = 1000
	MaxTimeoutMs     = 15000
	DefaultTimeoutMs = 5000
	MinMaxRPS        = 1
	MaxMaxRPS        = 50
	DefaultMaxRPS    = 20
	GlobalDeadline   = 120 * time.Second
	MaxBodyBytes     = 1 << 20
)

// Config is the validated benchmark configuration shared by API and CLI.
type Config struct {
	URL         string `json:"url"`
	Method      string `json:"method"`
	Requests    int    `json:"requests"`
	Concurrency int    `json:"concurrency"`
	TimeoutMs   int    `json:"timeoutMs"`
	MaxRPS      int    `json:"maxRps"`
	Authorized  bool   `json:"authorized"`
}

// DefaultConfig returns the documented defaults.
func DefaultConfig() Config {
	return Config{
		Method:      "GET",
		Requests:    DefaultRequests,
		Concurrency: DefaultConcur,
		TimeoutMs:   DefaultTimeoutMs,
		MaxRPS:      DefaultMaxRPS,
	}
}

// FieldError describes one invalid configuration field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError aggregates typed validation failures.
type ValidationError struct {
	Fields []FieldError `json:"fields"`
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, f.Field+": "+f.Message)
	}
	return "invalid configuration: " + strings.Join(parts, "; ")
}

func (e *ValidationError) add(field, message string) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: message})
}

// Validate checks structural limits and URL syntax. Policy checks are applied
// separately in ValidateWithPolicy and by the engine.
func (c Config) Validate() error {
	ve := &ValidationError{}
	if _, err := target.ParseTargetURL(c.URL); err != nil {
		ve.add("url", err.Error())
	}
	if c.Method != "GET" {
		ve.add("method", "only GET is supported")
	}
	if c.Requests < MinRequests || c.Requests > MaxRequests {
		ve.add("requests", fmt.Sprintf("must be between %d and %d", MinRequests, MaxRequests))
	}
	if c.Concurrency < MinConcurrency || c.Concurrency > MaxConcurrency {
		ve.add("concurrency", fmt.Sprintf("must be between %d and %d", MinConcurrency, MaxConcurrency))
	} else if c.Requests >= MinRequests && c.Concurrency > c.Requests {
		ve.add("concurrency", "must not exceed requests")
	}
	if c.TimeoutMs < MinTimeoutMs || c.TimeoutMs > MaxTimeoutMs {
		ve.add("timeoutMs", fmt.Sprintf("must be between %d and %d", MinTimeoutMs, MaxTimeoutMs))
	}
	if c.MaxRPS < MinMaxRPS || c.MaxRPS > MaxMaxRPS {
		ve.add("maxRps", fmt.Sprintf("must be between %d and %d", MinMaxRPS, MaxMaxRPS))
	}
	if !c.Authorized {
		ve.add("authorized", "you must confirm you are authorized to test this endpoint")
	}
	if len(ve.Fields) == 0 {
		pacing := time.Duration(float64(c.Requests-1) / float64(c.MaxRPS) * float64(time.Second))
		worst := pacing + time.Duration(c.TimeoutMs)*time.Millisecond
		if worst > GlobalDeadline {
			ve.add("maxRps", fmt.Sprintf("configuration cannot reasonably finish within the %s run deadline; lower requests, raise maxRps or lower timeout", GlobalDeadline))
		}
	}
	if len(ve.Fields) > 0 {
		return ve
	}
	return nil
}

// ValidateWithPolicy validates config limits and target policy.
func ValidateWithPolicy(c Config, policy *target.Policy) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if policy == nil {
		return &ValidationError{Fields: []FieldError{{Field: "url", Message: "target policy is required"}}}
	}
	if _, err := policy.ValidateTargetURL(c.URL); err != nil {
		return &ValidationError{Fields: []FieldError{{Field: "url", Message: err.Error()}}}
	}
	return nil
}

// Timeout returns the per-request timeout duration.
func (c Config) Timeout() time.Duration {
	return time.Duration(c.TimeoutMs) * time.Millisecond
}
