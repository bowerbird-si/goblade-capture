# Migrating from PHP

Translate capture definitions and calls from ryangjchandler/blade-capture-directive to GoBlade.

## Register and translate a block

Use `capture.New` where your app creates the engine. This replaces the PHP package’s Composer-discovered service provider.

| PHP Blade | GoBlade |
| --- | --- |
| `@capture($badge, $label, $kind = 'info')` | `@capture(badge, label, kind = 'info')` |
| `@endcapture` | `@endcapture` |
| `{{ $badge('New') }}` | `{{ badge('New') }}` |
| `@php($text = $badge('New'))` | `@let(text := badge('New'))` |
| `@if ($badge('New'))` | `@if (badge('New').String() != '')` |

Keep capture markers on separate lines or separate them with whitespace. Laravel can relocate a later closer when two closers touch. GoBlade keeps the marker after a word character as literal text.

## Differences from PHP

| PHP feature | GoBlade behavior |
| --- | --- |
| Named arguments, variadic parameters, type declarations, and references | Pass arguments by position, use a list for a variable number of items, and return values explicitly when needed. |
| Constant expression defaults | Defaults can call helpers and evaluate GoBlade function literals. Replace PHP constants with their values. |
| Internal `$args` binding | `args` is an ordinary parameter or view variable. |
| Array, append, or object-property targets | Store the partial in a plain variable first, then use that value in a map or list. |
| Object mutation visible through a PHP closure | GoBlade captures the referenced bindings at definition. Go pointers and other reference values retain their Go semantics. Rebinding after definition leaves the captured value intact. |
| Recursion through an object-property target | Pass the callable as a parameter when you need explicit recursion. The [capture limits](security.md#render-limits) apply. |
| Every view variable available to a view included from the body | Pass inputs explicitly via the include’s data map. The port snapshots identifiers referenced in the capture source and its defaults. |
| Stacks, sections, fragments, and once keys shared with the caller | Each call has local render state. Move shared state directives to the enclosing view. |
| PHP code and direct output-buffer access | Rewrite the computation using a GoBlade `@code` block or a Go helper. |

GoBlade reports its own error kinds and messages. The suite [pins both outcomes](../testdata/differences.json) for differences and for errors with different diagnostics.
