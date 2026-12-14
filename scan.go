package capture

import "strings"

func letter(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_'
}

func word(c byte) bool { return letter(c) || c >= '0' && c <= '9' }

func nameEnd(s string, i int) int {
	for i < len(s) && word(s[i]) {
		i++
	}
	return i
}

func space(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v'
}

func skipSpace(s string, i int) int {
	for i < len(s) && space(s[i]) {
		i++
	}
	return i
}

// opaque skips a quoted literal or a GoBlade expression comment.
func opaque(s string, i int) int {
	switch s[i] {
	case '\'', '"', '`':
		quote := s[i]
		for j := i + 1; j < len(s); j++ {
			if s[j] == '\\' && quote != '`' {
				j++
			} else if s[j] == quote {
				return j + 1
			}
		}
		return len(s)
	case '/':
		if strings.HasPrefix(s[i:], "//") {
			if n := strings.IndexAny(s[i+2:], "\r\n"); n >= 0 {
				return i + 2 + n + 1
			}
			return len(s)
		}
		if strings.HasPrefix(s[i:], "/*") {
			return through(s, i+2, "*/")
		}
	}
	return i
}

func through(s string, start int, end string) int {
	if n := strings.Index(s[start:], end); n >= 0 {
		return start + n + len(end)
	}
	return len(s)
}

// expressionEnd finds a delimiter at the outermost expression level. The
// engine still checks expression syntax after lowering.
func expressionEnd(s string, start int, delimiter string) int {
	var depth int
	for i := start; i < len(s); {
		if depth == 0 && strings.HasPrefix(s[i:], delimiter) {
			return i
		}
		if end := opaque(s, i); end != i {
			i = end
			continue
		}
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth < 0 {
				return -1
			}
		}
		i++
	}
	return -1
}

// rawEnd finds the first case-insensitive raw PHP or verbatim closer.
func rawEnd(s string, start int, name string) int {
	for i := start; i+len(name) < len(s); i++ {
		if s[i] == '@' && strings.EqualFold(s[i+1:i+1+len(name)], name) {
			return i + 1 + len(name)
		}
	}
	return len(s)
}

func echoEnd(s string, i int) int {
	for _, pair := range [][2]string{{"{{{", "}}}"}, {"{{", "}}"}, {"{!!", "!!}"}} {
		if strings.HasPrefix(s[i:], pair[0]) {
			end := expressionEnd(s, i+len(pair[0]), pair[1])
			if end < 0 {
				return len(s)
			}
			return end + len(pair[1])
		}
	}
	return i
}

func componentEnd(s string, start int, namespaces map[string]string) int {
	i := start + 1
	if i < len(s) && s[i] == '/' {
		i++
	}
	begin := i
	for i < len(s) && (word(s[i]) || s[i] == '-' || s[i] == '.') {
		i++
	}
	_, registered := namespaces[s[begin:i]]
	if !strings.HasPrefix(s[begin:i], "x-") && !(i < len(s) && s[i] == ':' && (registered || s[begin:i] == "x")) {
		return start
	}

	// Quotes here delimit attributes, so a backslash is an ordinary byte.
	var quote byte
	for ; i < len(s); i++ {
		if strings.HasPrefix(s[i:], "{{--") {
			i = through(s, i+4, "--}}") - 1
			continue
		}
		if end := echoEnd(s, i); end != i {
			i = end - 1
			continue
		}
		c := s[i]
		if c == quote {
			quote = 0
		} else if quote == 0 {
			switch c {
			case '\'', '"':
				quote = c
			case '>':
				return i + 1
			}
		}
	}
	return len(s)
}

// directiveBoundary mirrors the word check used for custom Blade directives.
func directiveBoundary(s string, i int) bool {
	return i == 0 || !word(s[i-1])
}

func codeEnd(s string, start int) (bodyEnd, end int) {
	for i := start; i < len(s); {
		if s[i] == '@' && directiveBoundary(s, i) && (i == 0 || s[i-1] != '@') {
			end := nameEnd(s, i+1)
			if strings.EqualFold(s[i+1:end], "endcode") {
				return i, end
			}
		}
		if end := opaque(s, i); end != i {
			i = end
		} else if strings.HasPrefix(s[i:], "{{--") {
			i = through(s, i+4, "--}}")
		} else {
			i++
		}
	}
	return len(s), len(s)
}

func skipHorizontal(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

type templateToken struct {
	name                         string
	start, end, argStart, argEnd int
}

// templateScanner visits directives and expression-bearing regions without
// treating their contents as directive source.
func escapedEchoEnd(s string, i int) int {
	for _, pair := range [][2]string{{"{{{", "}}}"}, {"{{", "}}"}, {"{!!", "!!}"}} {
		if strings.HasPrefix(s[i:], pair[0]) {
			return through(s, i+len(pair[0]), pair[1])
		}
	}
	return i
}

// closerArgEnd scans balanced parentheses on @endcapture(...) without failing
// on unmatched brackets or braces inside the discarded argument text.
func closerArgEnd(s string, start int) int {
	depth := 0
	for i := start; i < len(s); {
		if end := opaque(s, i); end != i {
			i = end
			continue
		}
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return i
			}
			depth--
		}
		i++
	}
	return -1
}

type templateScanner struct {
	source       string
	namespaces   map[string]string
	pos          int
	parenIndexed bool
	parenMatches map[int]int
}

func sameLineQuoteEnd(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\n', '\r':
			if q != '`' {
				return i
			}
		case '\\':
			if q != '`' {
				j++
			}
		case q:
			return j + 1
		}
	}
	return i
}

func (l *templateScanner) indexParensFrom(start int) {
	l.parenIndexed = true
	s := l.source
	var stack []int
	for i := start; i < len(s); {
		switch s[i] {
		case '\'', '"', '`':
			if end := sameLineQuoteEnd(s, i); end != i {
				i = end
				continue
			}
		case '/':
			if end := opaque(s, i); end != i {
				i = end
				continue
			}
		case '(':
			stack = append(stack, i)
		case ')':
			if len(stack) > 0 {
				open := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if l.parenMatches == nil {
					l.parenMatches = make(map[int]int)
				}
				l.parenMatches[open] = i
			}
		}
		i++
	}
}

func (l *templateScanner) skipEscapedArgs(start int) int {
	s := l.source
	open := skipHorizontal(s, start)
	if open >= len(s) || s[open] != '(' {
		return start
	}
	if l.parenIndexed {
		if closeIdx, ok := l.parenMatches[open]; ok {
			return closeIdx + 1
		}
		return start
	}
	if end := expressionEnd(s, open+1, ")"); end >= 0 {
		return end + 1
	}
	// First unclosed escaped argument triggers a single O(N) pass over the
	// remainder of the template so later balanced escapes remain exact in O(1).
	l.indexParensFrom(open)
	if closeIdx, ok := l.parenMatches[open]; ok {
		return closeIdx + 1
	}
	return start
}

func (l *templateScanner) next() (templateToken, bool) {
	s := l.source
	for i := l.pos; i < len(s); i = l.pos {
		l.pos++
		switch {
		case strings.HasPrefix(s[i:], "{{--"):
			l.pos = through(s, i+4, "--}}")
		case s[i] == '{':
			if end := echoEnd(s, i); end != i {
				l.pos = end
				return templateToken{start: i, end: end, argStart: i, argEnd: end}, true
			}
		case s[i] == '<':
			if end := componentEnd(s, i, l.namespaces); end != i {
				l.pos = end
				return templateToken{name: "<component>", start: i, end: end, argStart: i, argEnd: end}, true
			}
		case s[i] == '@' && i+1 < len(s):
			switch s[i+1] {
			case '@':
				l.pos = l.skipEscapedArgs(nameEnd(s, i+2))
				continue
			case '{':
				l.pos = escapedEchoEnd(s, i+1)
				continue
			}
			if !letter(s[i+1]) {
				continue
			}
			endName := nameEnd(s, i+1)
			name := s[i+1 : endName]
			open := skipHorizontal(s, endName)
			hasArgs := open < len(s) && s[open] == '('
			raw := strings.ToLower(name)
			if (raw == "verbatim" || raw == "php" && !hasArgs) && (endName == len(s) || s[endName] != ':') {
				l.pos = rawEnd(s, endName, "end"+raw)
				continue
			}
			if !directiveBoundary(s, i) {
				l.pos = endName
				continue
			}
			if raw == "code" && !hasArgs && (endName == len(s) || s[endName] != ':') {
				bodyEnd, end := codeEnd(s, endName)
				l.pos = end
				return templateToken{start: i, end: end, argStart: endName, argEnd: bodyEnd}, true
			}
			if name == "capture" {
				open = skipSpace(s, endName)
				hasArgs = open < len(s) && s[open] == '('
			}
			token := templateToken{name: name, start: i, end: endName}
			l.pos = endName
			if hasArgs {
				token.argStart = open + 1
				if name == "endcapture" {
					token.argEnd = closerArgEnd(s, open+1)
				} else {
					token.argEnd = expressionEnd(s, open+1, ")")
				}
				if token.argEnd < 0 {
					l.pos = len(s)
				} else {
					token.end = token.argEnd + 1
					l.pos = token.end
				}
			}
			return token, true
		}
	}
	return templateToken{}, false
}

// componentExpressions visits expression-valued attributes and echoes in
// component tags. Plain attribute text can contain capture markers.
func componentExpressions(tag string, visit func(string)) {
	i := 1
	// Skip the component tag name itself.
	for i < len(tag) && !space(tag[i]) && tag[i] != '>' && tag[i] != '/' {
		i++
	}
	for i < len(tag) {
		i = skipSpace(tag, i)
		if i >= len(tag) || tag[i] == '>' {
			break
		}
		if tag[i] == '/' {
			i++
			continue
		}
		if strings.HasPrefix(tag[i:], "{{--") {
			i = through(tag, i+4, "--}}")
			continue
		}
		if end := echoEnd(tag, i); end != i {
			visit(tag[i:end])
			i = end
			continue
		}
		start := i
		for i < len(tag) && !space(tag[i]) && tag[i] != '=' && tag[i] != '>' && tag[i] != '/' {
			i++
		}
		if i == start {
			i++
			continue
		}
		name := tag[start:i]
		i = skipSpace(tag, i)
		if i >= len(tag) || tag[i] != '=' {
			// Handle shorthand bound attribute syntax like :$label.
			if strings.HasPrefix(name, ":$") && len(name) > 2 {
				visit(name[2:])
			}
			continue
		}
		i = skipSpace(tag, i+1)
		if i >= len(tag) || tag[i] != '\'' && tag[i] != '"' {
			continue
		}
		quote := tag[i]
		start = i + 1
		i = start
		for i < len(tag) && tag[i] != quote {
			if end := echoEnd(tag, i); end != i {
				visit(tag[i:end])
				i = end
			} else {
				i++
			}
		}
		if strings.HasPrefix(name, ":") && !strings.HasPrefix(name, "::") {
			visit(tag[start:i])
		}
		if i < len(tag) {
			i++
		}
	}
}
