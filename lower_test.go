package capture

import (
	"strings"
	"testing"

	"github.com/bowerbird-si/goblade"
)

func FuzzLower(f *testing.F) {
	for _, source := range []string{
		"",
		"@capture(f, x = [1, 2]){{ x }} @endcapture",
		"@capture(f,x = func(p, q) => p)\r\n\r\n@endcapture(ignored)",
		"@code(a := '@endcapture') @capture(f) body @endcapture",
		"{{-- @capture(x) --}} @verbatim\n @endcapture @endverbatim",
		"<x-box :title=\"'@capture(x)'\"> @capture(x) @endcapture </x-box>",
		"@section( @capture(f)",
	} {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		src := goblade.Source{Name: "fuzz", Text: source}
		got, err := lower(src, goblade.PrecompilerContext{}, nil)
		if err != nil {
			return
		}
		if strings.Count(got, "\n") != strings.Count(source, "\n") {
			t.Fatalf("lowering changed the number of source lines")
		}
		second, err := lower(goblade.Source{Name: src.Name, Text: got}, goblade.PrecompilerContext{}, nil)
		if err != nil || second != got {
			t.Fatalf("lowering is not idempotent: %v", err)
		}
	})
}
