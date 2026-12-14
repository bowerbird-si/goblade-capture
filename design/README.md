# Design

GoBlade 0.8.0 provides expression closures and synchronous lazy directive callbacks. A lazy callback expires when the directive returns, so it cannot serve as a callable partial. The port lowers the directive pair in a precompiler. At the definition, a Go helper receives the partial source and the values of the names referenced by its body and defaults. It returns a callable that renders the body through the same engine, with a new render scope and a cancellation context derived from the caller.

The scanner pairs only active markers. It leaves Blade comments, escaped directives, echoes, raw blocks, directive arguments, and component tags for GoBlade to parse. The generated source hides embedded template syntax from the engine’s pre-expression lexer and preserves line feeds at the definition. An error in an inline partial is relocated to its original source line.

Partial calls share the engine configuration and loader. Callers and partials have separate output, work, stack, section, fragment, and once state. The engine’s budgets apply during each render. The port adds bounds on the depth and number of nested partial calls. There is no global registry of synthetic views or per-render data.

The `__goblade_capture` prefix is reserved for generated bindings. The precompiler creates view-level cells for captures inside built-in scoped blocks. It opts into GoBlade’s view-hook scope path so definitions inside includes stay local. Header errors are reported during lowering. GoBlade parses the expressions inside the deferred source when a call first renders it.

The Rust port owns the PHP fixtures. `testdata/cases` contains inputs adapted to GoBlade, and `testdata/differences.json` pins both sides of any differences, including error kind and message.
