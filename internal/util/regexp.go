package util

import (
	"fmt"
	"regexp"
	"strings"
)

// BuildRegexp builds a regexp from a pattern string.
// it replaces all newlines and spaces with a pipe character.
// it also wraps the pattern with ^ and $ to ensure that the pattern matches the entire string.
func BuildRegexp(pattern string) (*regexp.Regexp, error) {
	pattern = strings.TrimSpace(pattern)
	pattern = strings.ReplaceAll(pattern, "\n", " ")
	pattern = strings.ReplaceAll(pattern, " ", "|")
	return regexp.Compile(fmt.Sprintf(`^(%s)$`, pattern))
}
