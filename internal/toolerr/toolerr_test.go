package toolerr

import "testing"

// Every code is a distinct, non-empty slug: a duplicate would make two
// failures indistinguishable to a client that branches on the code.
func TestCodesAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range []string{CodeInvalidArguments, CodeMissingArgument, CodeUpstreamError, CodeUpstreamTimeout, CodeInternalError} {
		if c == "" || seen[c] {
			t.Errorf("code %q is empty or repeated", c)
		}
		seen[c] = true
	}
}
