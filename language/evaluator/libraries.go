package evaluator

import (
	"io"
	"strings"

	"dscript/object"
)

// Libraries lists what "from system/..." can import: for each library path,
// its names and the members of each name. The checker uses it, so it cannot
// disagree with what the interpreter really offers.
func Libraries() map[string]map[string]map[string]bool {
	in := New("", io.Discard, io.Discard, strings.NewReader(""))
	out := map[string]map[string]map[string]bool{}
	for path, names := range in.system {
		out[path] = map[string]map[string]bool{}
		for name, value := range names {
			members := map[string]bool{}
			if ns, ok := value.(*object.Namespace); ok {
				for member := range ns.Members {
					members[member] = true
				}
			}
			out[path][name] = members
		}
	}
	return out
}
