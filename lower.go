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
	locals                  map[string]int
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

func countLineBreaks(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' {
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			n++
		} else if s[i] == '\n' {
			n++
		}
	}
	return n
}

func recordTokenLocals(tok templateToken, s string, frame map[string]int) {
	if tok.argEnd <= tok.argStart {
		return
	}
	arg := s[tok.argStart:tok.argEnd]
	switch strings.ToLower(tok.name) {
	case "let", "code", "":
		// Scan short variable declarations (x := ... or a, b := ...) in @let / @code.
		if tok.name == "" && !strings.HasPrefix(s[tok.start:], "@") {
			return
		}
		recordShortDecls(arg, frame)
	case "unset":
		for part := range strings.SplitSeq(arg, ",") {
			if name := headerName(part); name != "" {
				frame[name] = -1
			}
		}
	case "foreach", "forelse":
		// Handle "@foreach(items as k => v)" or "@foreach(items as v)".
		if idx := strings.Index(strings.ToLower(arg), " as "); idx >= 0 {
			rhs := arg[idx+4:]
			if left, right, ok := strings.Cut(rhs, "=>"); ok {
				if name := headerName(left); name != "" {
					frame[name] = 1
				}
				if name := headerName(right); name != "" {
					frame[name] = 1
				}
			} else if name := headerName(rhs); name != "" {
				frame[name] = 1
			}
		}
		frame["loop"] = 1
	case "for":
		if init, _, ok := strings.Cut(arg, ";"); ok {
			recordShortDecls(init, frame)
		}
	}
}

func recordShortDecls(s string, frame map[string]int) {
	for i := 0; i < len(s); {
		if end := opaque(s, i); end != i {
			i = end
			continue
		}
		if s[i] == ':' && i+1 < len(s) && s[i+1] == '=' {
			// Walk backwards to the start of the statement/comma list.
			j := i
			for j > 0 && s[j-1] != ';' && s[j-1] != '\n' && s[j-1] != '\r' && s[j-1] != '{' && s[j-1] != '}' && s[j-1] != '(' {
				j--
			}
			for part := range strings.SplitSeq(s[j:i], ",") {
				if name := headerName(part); name != "" {
					frame[name] = 1
				}
			}
			i += 2
			continue
		}
		i++
	}
}

func snapshotLocals(frames []map[string]int) map[string]int {
	merged := make(map[string]int)
	for _, f := range frames {
		maps.Copy(merged, f)
	}
	return merged
}

func isBranchSwitch(tok templateToken) bool {
	switch strings.ToLower(tok.name) {
	case "else", "elseif", "elseauth", "elseguest", "elsecan", "elsecannot", "elsecanany", "case", "default":
		return true
	case "empty":
		return tok.argStart == 0
	}
	return false
}

func lower(src goblade.Source, ctx goblade.PrecompilerContext, record func(string, []string)) (string, error) {
	s := src.Text
	if !strings.Contains(s, "@capture") && !strings.Contains(s, "@endcapture") {
		return s, nil
	}
	namespaces := ctx.TagNamespaces()
	type commitPoint struct {
		pos        int
		name       string
		cell       string
		parentCell string
	}
	type activeScope struct {
		start    int
		captures map[string]bool
	}
	var stack, outer []block
	var scopeStack []activeScope
	var preCells []struct {
		pos  int
		cell string
	}
	var postCommits []commitPoint
	cellByKey := make(map[string]string)
	ensureCell := func(scopeStart int, name string) string {
		key := strconv.Itoa(scopeStart) + ":" + name
		if cell, exists := cellByKey[key]; exists {
			return cell
		}
		cellName := fmt.Sprintf("%s_cell_%d_%s", factoryName, scopeStart, name)
		cellByKey[key] = cellName
		preCells = append(preCells, struct {
			pos  int
			cell string
		}{scopeStart, cellName})
		return cellName
	}
	frames := []map[string]int{{}}
	scanner := templateScanner{source: s, namespaces: namespaces}
	for tok, ok := scanner.next(); ok; tok, ok = scanner.next() {
		if tok.name != "capture" && tok.name != "endcapture" {
			if len(stack) == 0 {
				if isBranchSwitch(tok) && len(frames) > 1 {
					frames[len(frames)-1] = map[string]int{}
				}
				delta := scopeChange(tok, s)
				if delta > 0 {
					frames = append(frames, map[string]int{})
					scopeStack = append(scopeStack, activeScope{start: tok.start, captures: make(map[string]bool)})
				}
				recordTokenLocals(tok, s, frames[len(frames)-1])
				if delta < 0 {
					if len(scopeStack) > 0 {
						top := scopeStack[len(scopeStack)-1]
						scopeStack = scopeStack[:len(scopeStack)-1]
						for _, name := range slices.Sorted(maps.Keys(top.captures)) {
							cellName := cellByKey[strconv.Itoa(top.start)+":"+name]
							parentCell := ""
							if len(scopeStack) > 0 {
								parent := &scopeStack[len(scopeStack)-1]
								parentCell = ensureCell(parent.start, name)
								parent.captures[name] = true
							}
							postCommits = append(postCommits, commitPoint{
								pos:        tok.end,
								name:       name,
								cell:       cellName,
								parentCell: parentCell,
							})
						}
					}
					if len(frames) > 1 {
						frames = frames[:len(frames)-1]
					}
				}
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
			scopeStart := -1
			if len(scopeStack) > 0 {
				scopeStart = scopeStack[len(scopeStack)-1].start
			}
			b := block{start: tok.start, body: tok.end, scopeStart: scopeStart, locals: snapshotLocals(frames)}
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
				frames[len(frames)-1][b.name] = 1
				if len(scopeStack) > 0 {
					top := &scopeStack[len(scopeStack)-1]
					ensureCell(top.start, b.name)
					top.captures[b.name] = true
				}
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

	slices.SortFunc(preCells, func(a, b struct {
		pos  int
		cell string
	}) int {
		if a.pos != b.pos {
			return a.pos - b.pos
		}
		return strings.Compare(a.cell, b.cell)
	})

	var out strings.Builder
	var cursor int
	line := 1
	flushEvents := func(limit int) {
		for len(preCells) > 0 || len(postCommits) > 0 {
			nextPre := len(s) + 1
			if len(preCells) > 0 {
				nextPre = preCells[0].pos
			}
			nextPost := len(s) + 1
			if len(postCommits) > 0 {
				nextPost = postCommits[0].pos
			}
			if nextPre > limit && nextPost > limit {
				break
			}
			if nextPost <= nextPre {
				c := postCommits[0]
				postCommits = postCommits[1:]
				out.WriteString(s[cursor:c.pos])
				line += countLineBreaks(s[cursor:c.pos])
				cursor = c.pos
				prev := factoryName + "_prev_" + c.name
				// Insert an empty echo before @let so a preceding @endif/@endforeach
				// does not fuse with @let into an email-like token.
				cond := c.cell + ".Has()"
				if c.parentCell != "" {
					cond = c.cell + ".Propagate(" + c.parentCell + ")"
				}
				fmt.Fprintf(&out, "{{ \"\" }}@let(%s := %s_box(%s ?? nil))@unset(%s)@let(%s := %s ? %s_box(%s.Get()) : %s)@unset(%s)@unset(%s)",
					prev, factoryName, c.name, c.name, c.name, cond, factoryName, c.cell, prev, prev, c.cell)
			} else {
				c := preCells[0]
				preCells = preCells[1:]
				out.WriteString(s[cursor:c.pos])
				line += countLineBreaks(s[cursor:c.pos])
				cursor = c.pos
				fmt.Fprintf(&out, "@let(%s := %s_cell())", c.cell, factoryName)
			}
		}
	}

	for _, b := range outer {
		flushEvents(b.start)
		out.WriteString(s[cursor:b.start])
		line += countLineBreaks(s[cursor:b.body])
		cellName := ""
		if b.scopeStart >= 0 {
			cellName = cellByKey[strconv.Itoa(b.scopeStart)+":"+b.name]
		}
		writeBlock(&out, src, b, line, cellName, namespaces, record)
		line += countLineBreaks(s[b.body:b.end])
		cursor = b.end
	}
	flushEvents(len(s))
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

func syntax(src goblade.Source, offset int, message string) error {
	prefix := src.Text[:offset]
	lastBreak := strings.LastIndexAny(prefix, "\r\n")
	return &goblade.Error{Kind: goblade.ErrSyntax, File: src.Name,
		Line: 1 + countLineBreaks(prefix), Col: offset - lastBreak, Message: message}
}

func writeBlock(out *strings.Builder, src goblade.Source, b block, line int, cellName string, namespaces map[string]string, record func(string, []string)) {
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
	line -= countLineBreaks(template.String())
	template.WriteString(bodyLead)
	template.WriteString(body)
	template.WriteString(bodyTrail)

	// The body is a quoted GoBlade expression, so its original line breaks
	// are instead placed in a comment after the lowered assignment.
	binding := factoryName + "_value_" + strconv.Itoa(b.start)
	if cellName != "" {
		fmt.Fprintf(out, "@let(%s := %s_store(%s,%s(%q,%s,%s,%d,%d,%d,%s ?? nil", binding, factoryName, cellName, factoryName,
			b.name, sourceLiteral(template.String()), sourceLiteral(src.Name), line, required, len(b.params), keysName)
	} else {
		fmt.Fprintf(out, "@let(%s := %s(%q,%s,%s,%d,%d,%d,%s ?? nil", binding, factoryName,
			b.name, sourceLiteral(template.String()), sourceLiteral(src.Name), line, required, len(b.params), keysName)
	}
	names := bindingNames(body, b.params, namespaces)
	if record != nil {
		record(src.Name, names)
	}
	for _, name := range names {
		fmt.Fprintf(out, ",%q,%d,%s ?? nil", name, b.locals[name], name)
	}
	if cellName != "" {
		out.WriteString(")))")
	} else {
		out.WriteString("))")
	}
	fmt.Fprintf(out, "@unset(%s)@let(%s := %s_box(%s))@unset(%s)", b.name, b.name, factoryName, binding, binding)
	out.WriteString("{{--")
	out.WriteString(strings.Repeat("\n", countLineBreaks(s[b.start:b.end])))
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
