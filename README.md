# goblade-capture

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/goblade-capture/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/goblade-capture/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/goblade-capture) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/goblade-capture/) [![PHP parity: core](https://img.shields.io/badge/parity-core%20%C2%B7%2096%20fixtures-green?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`ryangjchandler/blade-capture-directive`](https://github.com/ryangjchandler/blade-capture-directive). Store a GoBlade block in a variable with `@capture` and call it later with arguments.

## Quick start

```shellscript
go get github.com/bowerbird-si/goblade-capture
```

```go
package capture_test

import (
	"fmt"
	"strings"

	"github.com/bowerbird-si/goblade-capture"
)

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
```

## PHP parity

<!-- kit:parity -->
Follows [ryangjchandler/blade-capture-directive](https://github.com/ryangjchandler/blade-capture-directive) 1.1.1 (commit `3f9e80b56ff6`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| core | 51 | 34 | 17 | 0 | 96 | 2026-12-14 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/goblade-capture/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- Build the engine with `capture.New` to register the directives. The port uses standalone GoBlade and its diagnostics.
- The scanner leaves a marker after a word character as literal text. Put adjacent closers on separate lines to avoid Laravel’s closer relocation rule.
- Pass arguments by position. Use a list in place of variadic parameters. GoBlade binds ordinary template values without PHP parameter types, coercion, or references.
- Defaults can call GoBlade helpers and use function literals. The name `args` works as both a parameter and a view variable.
- Capture into a variable before placing the callable in a map or list. GoBlade captures bindings referenced at definition. Go reference values retain their Go semantics, and explicit recursion is bounded.
- Pass data explicitly to includes when those values are used only inside the included view. Stack, section, fragment, and once state is local to each call.
- Rewrite PHP expressions and output-buffer operations as GoBlade expressions, template code, or Go helpers.

See [Migrating from PHP](docs/migrating-from-php.md) and the [parity matrix](parity.toml).

## Installation and configuration

Pass GoBlade options such as `goblade.WithLoader` to `capture.New` to configure the engine. The [getting started guide](docs/getting-started.md) covers arguments, scope, and output.

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/goblade-capture` | none | — | — | 1.27 |
<!-- /kit:compatibility -->

The directives target GoBlade v0.10.0.

<!-- kit:counts -->
13 tests · 96 PHP fixtures · 1 fuzz target (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`oxblade-capture`](https://github.com/bowerbird-si/oxblade-capture): the Rust version of this package.
- [`goblade`](https://github.com/bowerbird-si/goblade) ([docs](https://oss.bowerbird.si/goblade/)): the Blade engine that renders the directives.
<!-- /kit:related -->

## Contributing

Issues and pull requests of any size are welcome, including AI-assisted changes. Please say what you checked.
Run `scripts/kit ci` before opening a pull request. See [Contributing](CONTRIBUTING.md) and open an issue if you are unsure where to start.

## Credits

Based on [`ryangjchandler/blade-capture-directive`](https://github.com/ryangjchandler/blade-capture-directive). Its licence is in [NOTICE](NOTICE).

## Status and licence

Version 0.1.0 is alpha. Maintenance is active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
