package capture_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/goblade-capture"
)

func TestDeferredAndDefaults(t *testing.T) {
	var calls atomic.Int32
	engine := capture.New(goblade.WithShare("next", func() int { return int(calls.Add(1)) }))
	const definition = "@capture(label, n = next())<b>{{ n }}</b>@endcapture"
	for _, tc := range []struct {
		source, want string
		calls        int32
	}{
		{definition + " OK", "OK", 0},
		{definition + "{{ label(5) }}", "<b>5</b>", 0},
		{definition + "{{ label() }}", "<b>1</b>", 1},
		{definition + "{{ label() }}", "<b>2</b>", 2},
	} {
		got, err := engine.RenderString(tc.source, nil)
		if err != nil || strings.TrimSpace(got) != tc.want || calls.Load() != tc.calls {
			t.Fatalf("got %q, %v, %d calls; want %q and %d calls", got, err, calls.Load(), tc.want, tc.calls)
		}
	}
}

func TestCaptureRebindsLocal(t *testing.T) {
	for _, source := range []string{
		`@let(label := 'before'){{ label }}|@capture(label)after @endcapture{{ label() }}`,
		`@let(label := 'before'){{ label }}|@if(true)@capture(label)after @endcapture @endif{{ label() }}`,
	} {
		out, err := capture.New().RenderString(source, nil)
		if err != nil || !strings.HasPrefix(out, "before|") || strings.TrimSpace(strings.TrimPrefix(out, "before|")) != "after" {
			t.Fatalf("got %q, %v", out, err)
		}
	}
}

func TestBodyDiagnostics(t *testing.T) {
	engine := capture.New(goblade.WithLoader(goblade.MemoryLoader(map[string]string{
		"page":   "first\n@capture(outer)\n@capture(inner)\n{{ missing }}\n@endcapture\n{{ inner() }}\n@endcapture\n{{ outer() }}",
		"after":  "@capture(f)\na\nb\n@endcapture\n{{ 1 / 0 }}",
		"header": "first\n@if(false)\n@capture(f, x, x)body @endcapture\n@endif",
	})))
	for _, tc := range []struct {
		view string
		line int
		kind error
	}{
		{"page", 4, goblade.ErrMissingKey},
		{"after", 5, goblade.ErrType},
		{"header", 3, goblade.ErrSyntax},
	} {
		t.Run(tc.view, func(t *testing.T) {
			_, err := engine.Render(tc.view, nil)
			var detail *goblade.Error
			if !errors.Is(err, tc.kind) || !errors.As(err, &detail) || detail.Line != tc.line || detail.File != tc.view {
				t.Fatalf("want %v at %s:%d, got %v", tc.kind, tc.view, tc.line, err)
			}
		})
	}
}

func TestHeaderBoundaries(t *testing.T) {
	engine := capture.New()
	for _, tc := range []struct{ header, want string }{
		{"", "identifier"},
		{"f,,", "invalid @capture parameter"},
		{"f,x=", "empty default"},
		{"f,x,x", "duplicate"},
		{"f,__goblade_capture", "invalid @capture parameter"},
		{"f,x }", "unclosed"},
	} {
		t.Run(tc.header, func(t *testing.T) {
			_, err := engine.RenderString("@capture("+tc.header+") body @endcapture", nil)
			if !errors.Is(err, goblade.ErrSyntax) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want syntax error containing %q", err, tc.want)
			}
		})
	}
}

func TestProtectedSource(t *testing.T) {
	engine := capture.New(goblade.WithLoader(goblade.MemoryLoader(map[string]string{
		"components.box":    `@props({label: ''})<i>{{ label }}</i>{{ slot }}`,
		"components.ui-box": `@props({label: ''})<i>{{ label }}</i>{{ slot }}`,
	})), goblade.WithTagNamespace("ui", "ui"))
	source := "@capture(f)It's {{ label }} " +
		`<x-box title="@endcapture" :label="label"/><ui:box title="@capture(no)" :label="label"/>` +
		` @code(s := '@endcapture') {{ s }} {{-- @endcapture --}}` +
		" @code\nraw := '@endcode @endcapture'\n@endcode\n" +
		`{{ "@capture(unpaired)" }} @@endcapture @{{ "@endcapture" }} ` +
		"@verbatim @endcapture @endverbatim\n@endcapture\n{{ f() }}"
	got, err := engine.RenderString(source, map[string]any{"label": "<label>"})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"It's", "&lt;label&gt;", "<i>&lt;label&gt;</i>", "@capture(unpaired)", "@endcapture"} {
		if !strings.Contains(got, text) {
			t.Errorf("missing %q in %q", text, got)
		}
	}
}

func TestPHPSyntaxRemainsEngineError(t *testing.T) {
	for _, source := range []string{
		"@capture(f) @php echo '@endcapture'; @endphp @endcapture{{ f() }}",
		"@capture(f) @php(echo('@endcapture')) @endcapture{{ f() }}",
	} {
		_, err := capture.New().RenderString(source, nil)
		if !errors.Is(err, goblade.ErrSyntax) || strings.Contains(err.Error(), "expected @endcapture") {
			t.Fatalf("got %v, want GoBlade's PHP syntax error", err)
		}
	}
}

func TestCaptureLimits(t *testing.T) {
	cases := []struct {
		name, source string
		options      []goblade.Option
	}{
		{"recursion through argument", "@capture(f, self){{ self(self) }}@endcapture{{ f(f) }}", nil},
		{"nested calls", "@capture(leaf) x @endcapture\n@capture(f)@for(i := 0; i < 300; i++){{ leaf() }}@endfor @endcapture{{ f() }}", nil},
		{"output", "@capture(f)" + strings.Repeat("x", 256) + " @endcapture{{ f() }}", []goblade.Option{goblade.MaxOutputBytes(128)}},
		{"lowered source", "@capture(f) hi @endcapture{{ f() }}", []goblade.Option{goblade.MaxSourceBytes(96)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := capture.New(tc.options...).RenderString(tc.source, nil)
			if !errors.Is(err, goblade.ErrLimit) {
				t.Fatalf("got %v, want render limit", err)
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	engine := capture.New(goblade.WithShare("stop", func() string { cancel(); return "" }))
	_, err := engine.RenderString("@capture(f){{ stop() }} @endcapture{{ f() }}", nil, goblade.WithContext(ctx))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
}

func TestConcurrentRenders(t *testing.T) {
	const page = `@capture(f, suffix){{ name }}{{ suffix }} @endcapture{{ f('!') }}`
	engine := capture.New(goblade.WithLoader(goblade.MemoryLoader(map[string]string{"page": page})))
	for i := range 32 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			name := fmt.Sprintf("render-%d", i)
			got, err := engine.Render("page", map[string]any{"name": name})
			if err != nil || strings.TrimSpace(got) != name+"!" {
				t.Fatalf("got %q, %v, want %s!", got, err, name)
			}
		})
	}
}

func TestCookbook(t *testing.T) {
	doc, err := os.ReadFile("docs/cookbook.md")
	if err != nil {
		t.Fatal(err)
	}
	engine := capture.New(goblade.WithLoader(goblade.MemoryLoader(map[string]string{
		"card": `{{ badge('New') }}`,
	})))
	sections := strings.Split(string(doc), "```blade\n")
	want := []string{"<td>One</td>", "<b>New</b>", "<b>New</b>"}
	if len(sections)-1 != len(want) {
		t.Fatalf("found %d snippets, want %d", len(sections)-1, len(want))
	}
	for i, section := range sections[1:] {
		template, _, _ := strings.Cut(section, "```")
		out, err := engine.RenderString(template, map[string]any{"messages": []string{"One", "Two"}})
		if err != nil || !strings.Contains(out, want[i]) {
			t.Errorf("snippet %d got %q, %v, want %q", i+1, out, err, want[i])
		}
	}
}

func TestGateRegressions(t *testing.T) {
	t.Run("scoped-capture-replaces-typed-local", func(t *testing.T) {
		got, err := capture.New().RenderString(`@if(true)@let(f := 42)@capture(f) X @endcapture @endif{{ f() }}`, nil)
		if err != nil || strings.TrimSpace(got) != "X" {
			t.Fatalf("got %q, %v; want X", got, err)
		}
	})

	t.Run("snapshot-preserves-nil-and-component-attrs", func(t *testing.T) {
		got, err := capture.New().RenderString(`@let(x := nil)@capture(f){{ x == nil }}@endcapture{{ f() }}`, nil)
		if err != nil || strings.TrimSpace(got) != "true" {
			t.Fatalf("nil local: got %q, %v; want true", got, err)
		}
		got, err = capture.New().RenderString(`@capture(f){{ x == nil }}@endcapture{{ f() }}`, map[string]any{"x": nil})
		if err != nil || strings.TrimSpace(got) != "true" {
			t.Fatalf("nil view data: got %q, %v; want true", got, err)
		}
		engine := capture.New(goblade.WithLoader(goblade.MemoryLoader(map[string]string{
			"components.box": `@props({label: '', loose: false})[{{ label }}]`,
		})))
		got, err = engine.RenderString(`@capture(f)<x-box :$label /><x-box loose :label="label" />@endcapture{{ f() }}`, map[string]any{"label": "ok"})
		if err != nil || strings.TrimSpace(got) != "[ok][ok]" {
			t.Fatalf("component shorthand/bare attr: got %q, %v; want [ok][ok]", got, err)
		}
	})

	t.Run("protected-regions-and-cr-lines", func(t *testing.T) {
		engine := capture.New()
		got, err := engine.RenderString("@capture(f)@{{ this isn't @endcapture }}@endcapture{{ f() }}", nil)
		if err != nil || !strings.Contains(got, "{{ this isn't @endcapture }}") {
			t.Fatalf("escaped echo with quote: got %q, %v", got, err)
		}
		got, err = engine.RenderString("@capture(f)@code // comment\r@endcode ok @endcapture{{ f() }}", nil)
		if err != nil || strings.TrimSpace(got) != "ok" {
			t.Fatalf("cr line comment in @code: got %q, %v", got, err)
		}
		_, err = engine.RenderString("first\r@capture(f)\r{{ missing }}\r@endcapture\r{{ f() }}", nil)
		var detail *goblade.Error
		if !errors.Is(err, goblade.ErrMissingKey) || !errors.As(err, &detail) || detail.Line != 3 {
			t.Fatalf("CR diagnostic line: got %v, want line 3", err)
		}
	})

	t.Run("closer-args-and-next-line-parens", func(t *testing.T) {
		engine := capture.New()
		got, err := engine.RenderString("@capture(f) ok @endcapture(]){{ f() }}", nil)
		if err != nil || strings.TrimSpace(got) != "ok" {
			t.Fatalf("closer with unmatched bracket: got %q, %v", got, err)
		}
		got, err = engine.RenderString("@capture(f) ok @endcapture\n(text){{ f() }}", nil)
		if err != nil || !strings.Contains(got, "(text)") || !strings.Contains(got, "ok") {
			t.Fatalf("parens on next line after closer: got %q, %v", got, err)
		}
	})

	t.Run("linear-unclosed-escaped-args", func(t *testing.T) {
		// Must finish linearly without quadratic rescans and preserve later balanced escapes.
		src := strings.Repeat("@@capture(", 4000) + "@capture(f) ok @endcapture{{ f() }}"
		got, err := capture.New(goblade.MaxSourceBytes(1<<20), goblade.MaxWork(10_000_000)).RenderString(src, nil)
		if err != nil || !strings.HasSuffix(strings.TrimSpace(got), "ok") {
			t.Fatalf("4000 @@capture(: err=%v", err)
		}
		got, err = capture.New().RenderString("@@if(\nIt's text\n@@if(@endcapture)\n@capture(f) ok @endcapture{{ f() }}", nil)
		if err != nil || !strings.Contains(got, "ok") {
			t.Fatalf("unclosed then apostrophe then balanced escape: got %q, %v", got, err)
		}
		got, err = capture.New().RenderString("@@if(\n@@if(`literal\n( @endcapture`)\n@capture(f) ok @endcapture{{ f() }}", nil)
		if err != nil || !strings.Contains(got, "ok") {
			t.Fatalf("unclosed then multiline backtick escape: got %q, %v", got, err)
		}
	})

	t.Run("nested-scope-and-else-branch-isolation", func(t *testing.T) {
		engine := capture.New()
		got, err := engine.RenderString(`@if(true)@if(true)@capture(f) X @endcapture @endif{{ f() }}@endif{{ f() }}`, nil)
		if err != nil || strings.Join(strings.Fields(got), "") != "XX" {
			t.Fatalf("nested scope capture: got %q, %v; want XX", got, err)
		}
		_, err = engine.RenderString(`@if(false)@let(x := nil)@else @capture(f){{ x == nil }}@endcapture @endif{{ f() }}`, nil)
		if !errors.Is(err, goblade.ErrMissingKey) {
			t.Fatalf("nil local from skipped if leaked into else: got %v, want ErrMissingKey", err)
		}
		got, err = engine.RenderString(`@if(true)@if(true)@capture(f) A @endcapture @endif @unset(f)@let(f := "other")@if(false)@capture(f) B @endcapture @endif{{ f }}@endif`, nil)
		if err != nil || strings.TrimSpace(got) != "other" {
			t.Fatalf("skipped nested capture overwrote later local: got %q, %v; want other", got, err)
		}
	})

	t.Run("shared-pointer-vs-value-snapshot", func(t *testing.T) {
		type box struct{ N int }
		obj := &box{N: 1}
		engine := capture.New(goblade.WithShare("mutate", func() string {
			obj.N = 2
			return ""
		}))
		got, err := engine.RenderString(`@let(arr := {'n': 1})@capture(f)[obj={{ obj.N }}|arr={{ arr['n'] }}]@endcapture{{ mutate() }}@code(arr = {'n': 2}){{ f() }}`, map[string]any{
			"obj": obj,
		})
		if err != nil || strings.TrimSpace(got) != "[obj=2|arr=1]" {
			t.Fatalf("shared pointer vs snapshot: got %q, %v; want [obj=2|arr=1]", got, err)
		}
	})
}
