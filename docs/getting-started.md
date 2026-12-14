# Getting started

Install goblade-capture, register the directives, and call a captured block with a label and a default.

```shellscript
go get github.com/bowerbird-si/goblade-capture
```

```go
package main

import (
	"fmt"
	"strings"

	"github.com/bowerbird-si/goblade-capture"
)

func main() {
	engine := capture.New()
	const template = `@capture(badge, label, kind = 'info')<span class="{{ kind }}">{{ label }}</span>@endcapture
{{ badge('<New>') }}`
	html, err := engine.RenderString(template, nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(strings.TrimSpace(html))
}
```

```html
<span class="info">&lt;New&gt;</span>
```

Pass options such as `goblade.WithLoader` to `capture.New` just as you would to `goblade.New`.
The same engine loads named views and renders the partials. The package targets standalone GoBlade and reserves the template binding prefix `__goblade_capture`.

## Define and call a partial

- The first argument to `@capture` is the variable to bind. Each remaining argument is a parameter name or `name = expression`. A trailing comma is allowed.
- Arguments fill parameters from the left. You must pass every position through the last required parameter. Extra arguments are ignored. Defaults are evaluated when needed in the definition’s scope.
- The body runs when called. It sees bindings referenced in its source as they stood at definition time. Parameters take precedence over those bindings.
- A capture in an `@if`, loop, `@once`, or section is visible afterward if that block ran. A new definition replaces the last one. An included view has its own bindings.
- Calling the variable returns trusted HTML. Escaped echoes inside the block still escape input.
- The port preserves the PHP padding at the definition and around the result. The sample trims the final output to show the markup.

[Use partials in other views](cookbook.md) or [translate a PHP template](migrating-from-php.md).
