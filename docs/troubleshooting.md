# Troubleshooting

Find the causes of capture syntax errors, missing bindings, and unexpected whitespace.

## Capture markers and headers

`goblade.ErrSyntax` reports a missing or stray closer, a missing target, or an invalid parameter header. Use a simple name as the first argument. Declare parameters with single commas and write a default expression after each equals sign.

Write lowercase `@capture` and `@endcapture` at a word boundary. Put each nested closer on its own line. Balanced arguments on the closer are ignored.

## Calls and scope

Calling a capture before the definition runs gives a GoBlade render error. Move the definition earlier or pass a callable as an argument. Printing the variable directly also gives a render error. Add parentheses to call it.

A call with too few arguments gives `goblade.ErrRender` and reports the required and supplied counts. If a required parameter follows a default, both positions must be supplied.

Captured bodies report a missing binding as `goblade.ErrMissingKey`. Define the value before the capture, or pass it as an argument. A call has its own bindings and a capture defined in a loop uses the iteration that created it.

## Unexpected whitespace

PHP’s directive adds a newline and twenty spaces at the definition, eight spaces before the body, and a newline and twelve spaces after a call. goblade-capture writes the same padding. Use `strings.TrimSpace` on the rendered string when its only significant content is the partial. With preformatted text, account for the padding when placing the capture.

## Limits

`goblade.ErrLimit` can come from the engine’s normal budgets or from a chain of captured calls. Reduce nesting or repeated calls. See [Render limits](security.md#render-limits).
