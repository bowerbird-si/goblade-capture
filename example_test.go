package capture_test

import (
	"fmt"
	"strings"

	"github.com/bowerbird-si/goblade-capture"
)

// ExampleNew renders a badge whose label is escaped inside the captured block.
func ExampleNew() {
	engine := capture.New()
	const template = `@capture(badge, label, kind = 'info')<span class="{{ kind }}">{{ label }}</span>@endcapture
{{ badge('<New>') }}`
	html, err := engine.RenderString(template, nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(strings.TrimSpace(html))
	// Output: <span class="info">&lt;New&gt;</span>
}
