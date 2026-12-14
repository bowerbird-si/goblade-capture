# Cookbook

Define a row once and call it in a loop, in another view, or from a map of partials.

## Call from a loop

```blade
@capture(cell, message)
    <td>{{ message }}</td>
@endcapture
<table>@foreach(message in messages){{ cell(message) }}@endforeach</table>
```

Give the partial an argument when each call needs a different value. A partial defined inside the loop captures the bindings of that iteration instead.

## Pass a capture to an include

```blade
@capture(badge, label)<b>{{ label }}</b>@endcapture
@include('card', {badge: badge})
```

In `card.blade.html`, call `{{ badge('New') }}`. A called block can also use `@include` in its body. Pass values explicitly when only the included template uses them.

## Choose a partial from a map

```blade
@capture(badge, label)<b>{{ label }}</b>@endcapture
@let(parts := {badge: badge})
{{ parts['badge']('New') }}
```

A capture target is a variable name. Use the resulting callable as a map value or list item.
