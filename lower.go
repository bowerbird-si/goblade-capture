package capture

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/bowerbird-si/goblade"
)

type parameter struct {
	name     string
	fallback string
}

type block struct {
	name                    string
	params                  []parameter
	start, body, close, end int
	scopeStart              int
}

func identifier(s string) bool {
	return s != "" && letter(s[0]) && nameEnd(s, 1) == len(s) && s != "_" &&
		!strings.HasPrefix(s, factoryName) && !keyword(s)
}

func keyword(s string) bool {
	switch s {
	case "nil", "true", "false", "if", "else", "func", "for", "range", "in", "return",
		"break", "continue", "var", "let", "_":
		return true
	}
	return false
}

func headerName(s string) string {
	skipTrivia := func(i int) int {
		for i < len(s) {
			i = skipSpace(s, i)
			if i == len(s) || s[i] != '/' {
				break
			}
			end := opaque(s, i)
			if end == i {
				break
			}
			i = end
		}
		return i
	}
	start := skipTrivia(0)
	end := nameEnd(s, start)
	if skipTrivia(end) != len(s) || !identifier(s[start:end]) {
		return ""
	}
	return s[start:end]
}

func parseHeader(s string, b *block) error {
	list := s
	names := make(map[string]bool)
	for index := 0; ; index++ {
		end := expressionEnd(list, 0, ",")
		more := end >= 0
		if !more {
			end = len(list)
		}
		part := strings.TrimSpace(list[:end])
		if index > 0 && part == "" && !more {
			break
		}
		if index == 0 {
			b.name = headerName(part)
			if b.name == "" {
				return fmt.Errorf("@capture needs an identifier as its target")
			}
		} else {
			left, fallback := part, ""
			equal := expressionEnd(part, 0, "=")
			if equal >= 0 {
				left, fallback = strings.TrimSpace(part[:equal]), strings.TrimSpace(part[equal+1:])
			}
			name := headerName(left)
			if name == "" {
				return fmt.Errorf("invalid @capture parameter %q", left)
			}
			if names[name] {
				return fmt.Errorf("duplicate @capture parameter %q", name)
			}
			if equal >= 0 && fallback == "" {
				return fmt.Errorf("empty default for @capture parameter %q", name)
			}
			names[name] = true
			b.params = append(b.params, parameter{name, fallback})
		}
		if !more {
			break
		}
		list = list[end+1:]
	}
	return nil
}

func lower(src goblade.Source, ctx goblade.PrecompilerContext) (string, error) {
	s := src.Text
	if !strings.Contains(s, "@capture") && !strings.Contains(s, "@endcapture") {
		return s, nil
	}
	namespaces := ctx.TagNamespaces()
	var stack, outer []block
	depth, scopeStart := 0, -1
	scanner := templateScanner{source: s, namespaces: namespaces}
	for tok, ok := scanner.next(); ok; tok, ok = scanner.next() {
		if tok.name != "capture" && tok.name != "endcapture" {
			if len(stack) == 0 {
				next := max(0, depth+scopeChange(tok, s))
				if depth == 0 && next > 0 {
					scopeStart = tok.start
				} else if next == 0 {
					scopeStart = -1
				}
				depth = next
			}
			continue
		}
		if tok.argEnd < 0 {
			return "", syntax(src, tok.start, "unclosed @"+tok.name+" arguments")
		}
		switch tok.name {
		case "capture":
			if tok.argStart == 0 {
				return "", syntax(src, tok.start, "@capture needs its target in parentheses")
			}
			b := block{start: tok.start, body: tok.end, scopeStart: scopeStart}
			if err := parseHeader(s[tok.argStart:tok.argEnd], &b); err != nil {
				return "", syntax(src, tok.start, err.Error())
			}
			stack = append(stack, b)
		case "endcapture":
			if len(stack) == 0 {
				return "", syntax(src, tok.start, "unexpected @endcapture")
			}
			b := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			b.close, b.end = tok.start, tok.end
			if len(stack) == 0 {
				outer = append(outer, b)
			}
		}
	}

	if len(stack) > 0 {
		return "", syntax(src, stack[len(stack)-1].start, "expected @endcapture")
	}
	if len(outer) == 0 {
		return s, nil
	}

	type hoist struct {
		at   int
		name string
	}
	var hoists []hoist
	names := make(map[string]bool)
	for _, b := range outer {
		if b.scopeStart >= 0 && !names[b.name] {
			hoists = append(hoists, hoist{b.scopeStart, b.name})
			names[b.name] = true
		}
	}

	var out strings.Builder
	var cursor int
	line := 1
	for _, b := range outer {
		for len(hoists) > 0 && hoists[0].at <= b.start {
			h := hoists[0]
			hoists = hoists[1:]
			out.WriteString(s[cursor:h.at])
			line += strings.Count(s[cursor:h.at], "\n")
			cursor = h.at
			// A writable cell in the containing frame lets branches and loops
			// replace it. Boxing preserves the type across those assignments.
			temp := factoryName + "_scope_" + h.name
			fmt.Fprintf(&out, "@let(%s := %s_box(%s ?? nil))@unset(%s)@let(%s := %s)@unset(%s)",
				temp, factoryName, h.name, h.name, h.name, temp, temp)
		}
		out.WriteString(s[cursor:b.start])
		line += strings.Count(s[cursor:b.body], "\n")
		writeBlock(&out, src, b, line, b.scopeStart >= 0, namespaces)
		line += strings.Count(s[b.body:b.end], "\n")
		cursor = b.end
	}
	out.WriteString(s[cursor:])
	return out.String(), nil
}

// scopeChange covers the standard directive families whose bodies create a
// lexical frame. Body-local captures are lowered separately when called.
func scopeChange(tok templateToken, s string) int {
	if tok.argEnd < 0 {
		return 0
	}
	switch strings.ToLower(tok.name) {
	case "if", "unless", "isset", "switch", "foreach", "forelse", "for", "while", "once",
		"push", "prepend", "pushonce", "prependonce", "pushif", "region", "fragment",
		"component", "componentfirst", "slot", "auth", "guest", "can", "cannot", "canany",
		"env", "production", "session", "context", "error", "hassection", "sectionmissing", "hasstack":
		return 1
	case "section":
		if expressionEnd(s[tok.argStart:tok.argEnd], 0, ",") < 0 {
			return 1
		}
	case "endif", "endunless", "endisset", "endswitch", "endforeach", "endforelse", "endfor", "endwhile",
		"endonce", "endpush", "endprepend", "endpushonce", "endprependonce", "endpushif", "endregion", "endfragment",
		"endcomponent", "endcomponentfirst", "endslot", "endauth", "endguest", "endcan", "endcannot", "endcanany",
		"endenv", "endproduction", "endsession", "endcontext", "enderror", "endsection", "stop", "show", "append", "overwrite":
		return -1
	case "empty":
		if tok.argStart > 0 {
			return 1
		}
	case "endempty":
		return -1
	case "<component>":
		if strings.HasPrefix(s[tok.start:], "</") {
			return -1
		}
		if !strings.HasSuffix(s[tok.start:tok.end], "/>") {
			return 1
		}
	}
	return 0
}

func skipDirectiveArgs(s string, start int) int {
	i := skipSpace(s, start)
	if i < len(s) && s[i] == '(' {
		if end := expressionEnd(s, i+1, ")"); end >= 0 {
			return end + 1
		}
	}
	return start
}

func syntax(src goblade.Source, offset int, message string) error {
	prefix := src.Text[:offset]
	return &goblade.Error{Kind: goblade.ErrSyntax, File: src.Name,
		Line: 1 + strings.Count(prefix, "\n"), Col: offset - strings.LastIndexByte(prefix, '\n'), Message: message}
}

func writeBlock(out *strings.Builder, src goblade.Source, b block, line int, predeclared bool, namespaces map[string]string) {
	s := src.Text
	body := s[b.body:b.close]
	var template strings.Builder
	template.WriteString(marker)
	required := 0
	for i, p := range b.params {
		if p.fallback == "" {
			required = i + 1
			continue
		}
		// Evaluate defaults before introducing any of the parameter names.
		fmt.Fprintf(&template, "@let(%s_%d := len(%s) > %d ? nil : (%s))",
			argumentsName, i, argumentsName, i, p.fallback)
	}
	for i, p := range b.params {
		if p.fallback == "" {
			fmt.Fprintf(&template, "@let(%s := %s[%d])", p.name, argumentsName, i)
		} else {
			fmt.Fprintf(&template, "@let(%s := len(%s) > %d ? %s[%d] : %s_%d)",
				p.name, argumentsName, i, argumentsName, i, argumentsName, i)
		}
	}
	line -= strings.Count(template.String(), "\n")
	template.WriteString(bodyLead)
	template.WriteString(body)
	template.WriteString(bodyTrail)

	// The body is a quoted GoBlade expression, so its original line feeds
	// are instead placed in a comment after the lowered assignment.
	binding := b.name
	assignment := "="
	if !predeclared {
		binding = factoryName + "_value_" + strconv.Itoa(b.start)
		assignment = ":="
	}
	fmt.Fprintf(out, "@let(%s %s %s(%q,%s,%s,%d,%d,%d", binding, assignment, factoryName,
		b.name, sourceLiteral(template.String()), sourceLiteral(src.Name), line, required, len(b.params))
	for _, name := range bindingNames(body, b.params, namespaces) {
		fmt.Fprintf(out, ",%q,%s ?? nil", name, name)
	}
	out.WriteString("))")
	if !predeclared {
		fmt.Fprintf(out, "@unset(%s)@let(%s := %s)@unset(%s)", b.name, b.name, binding, binding)
	}
	out.WriteString("{{--")
	out.WriteString(strings.Repeat("\n", strings.Count(s[b.start:b.end], "\n")))
	out.WriteString("--}}")
	out.WriteString("{{ " + strconv.Quote(padding) + " }}")
}

// bindingNames collects the identifiers the partial can refer to. The
// generated coalescing lookups skip unavailable names at the definition.
func bindingNames(body string, params []parameter, namespaces map[string]string) []string {
	set := make(map[string]bool)
	collect := func(s string) {
		for i := 0; i < len(s); {
			if end := opaque(s, i); end > i {
				i = end
				continue
			}
			if !letter(s[i]) {
				i++
				continue
			}
			end := nameEnd(s, i+1)
			name := s[i:end]
			if identifier(name) {
				set[name] = true
			}
			i = end
		}
	}
	scanner := templateScanner{source: body, namespaces: namespaces}
	for tok, ok := scanner.next(); ok; tok, ok = scanner.next() {
		if tok.name == "<component>" {
			componentExpressions(body[tok.start:tok.end], collect)
		} else if tok.argEnd > tok.argStart {
			collect(body[tok.argStart:tok.argEnd])
		}
	}
	for _, p := range params {
		collect(p.fallback)
	}
	return slices.Sorted(maps.Keys(set))
}

// GoBlade's raw blocks, comments and component tags are scanned before
// expressions. Hide their introducers in embedded template string literals.
var sourceEscapes = strings.NewReplacer("@", "\\x40", "{", "\\x7b", "<", "\\x3c")

func sourceLiteral(text string) string {
	return sourceEscapes.Replace(strconv.Quote(text))
}
