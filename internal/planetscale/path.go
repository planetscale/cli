package planetscale

import (
	"fmt"
	"strings"
)

// joinPath joins API path segments with "/". Unlike path.Join it does not
// clean the result, so a "." or ".." segment taken from user input stays in
// the path for newRequest to reject instead of retargeting the request.
func joinPath(elem ...string) string {
	parts := make([]string, 0, len(elem))
	for _, e := range elem {
		if e != "" {
			parts = append(parts, e)
		}
	}
	return strings.Join(parts, "/")
}

// validatePath rejects "." and ".." segments, which would resolve to a
// different endpoint than the one the request was built for.
func validatePath(p string) error {
	p, _, _ = strings.Cut(p, "?")
	for _, segment := range strings.Split(p, "/") {
		if segment == "." || segment == ".." {
			return fmt.Errorf("invalid API path %q: %q is not allowed as a path segment", p, segment)
		}
	}
	return nil
}
