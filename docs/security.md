# Security

Use capture directives in trusted application templates. Review the destination context before inserting captured HTML.

## Escaping

A call returns `goblade.HTML`, the equivalent of PHP’s `HtmlString`. Print it with `{{ ... }}` in HTML body content. Echoes inside the body apply GoBlade’s escaping rules to data. A value already marked as trusted HTML prints as markup.

A captured fragment can contain quotes, tags, or other markup. Encode data for its destination before using it in attributes, URLs, scripts, or styles. Raw echoes and component attributes still follow GoBlade’s rules.

## Render limits

The enclosing view and each partial render apply the engine’s configured source, work, iteration, depth, and output limits independently. The final echo is also subject to the enclosing view’s output limit. A chain of captured calls stops at 32 nested calls or 256 total calls within that chain. Cancellation passes from the caller to the partial.

GoBlade’s restricted environment is for untrusted templates. Register goblade-capture only where the source is trusted.

See the [security policy](../SECURITY.md) for private vulnerability reporting.
