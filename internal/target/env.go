package target

import (
	"strings"
)

// DefaultLocalOrigins are the native demo fixture origins.
var DefaultLocalOrigins = []string{"http://localhost:8081", "http://127.0.0.1:8081"}

// ParseLocalOrigins parses a comma-separated origin list.
func ParseLocalOrigins(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// PolicyFromEnv builds a policy from environment values. Local development
// mode requires GOBENCH_ALLOW_LOCAL=true. If enabled without explicit origins,
// only the native demo fixture origins are allowed.
func PolicyFromEnv(allowLocal bool, localOriginsRaw string) (*Policy, error) {
	origins := ParseLocalOrigins(localOriginsRaw)
	if allowLocal && len(origins) == 0 {
		origins = DefaultLocalOrigins
	}
	return NewPolicy(allowLocal, origins)
}
