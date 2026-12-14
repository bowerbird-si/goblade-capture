package capture

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/bowerbird-si/goblade"
)

const (
	factoryName   = "__goblade_capture"
	argumentsName = "__goblade_capture_arguments"
	keysName      = "__goblade_capture_keys"
	padding       = "\n                    "
	bodyLead      = "        "
	bodyTrail     = "\n            "
	marker        = "!"
	maxCallDepth  = 32
	maxTreeCalls  = 256
)

type callKey struct{}

type callTree struct {
	depth int
	calls *atomic.Int32
}

type captureCell struct {
	set bool
	val any
}

func (c *captureCell) Has() bool { return c != nil && c.set }
func (c *captureCell) Get() any {
	if c == nil {
		return nil
	}
	return c.val
}
func (c *captureCell) Propagate(parent *captureCell) bool {
	if c == nil || !c.set {
		return false
	}
	if parent != nil {
		parent.set = true
		parent.val = c.val
	}
	return true
}

// New builds a GoBlade engine with @capture and @endcapture registered.
// It is the Go equivalent of BladeCaptureDirectiveServiceProvider registering
// the pair with Blade::directive. Pass engine options such as WithLoader to
// configure both the main render and the captured partials.
func New(opts ...goblade.Option) *goblade.Engine {
	var engine *goblade.Engine
	var mu sync.RWMutex
	candidates := make(map[string]map[string]struct{})
	recordCandidates := func(view string, names []string) {
		if len(names) == 0 {
			return
		}
		if view == "<inline>" {
			view = ""
		}
		mu.Lock()
		defer mu.Unlock()
		set := candidates[view]
		if set == nil {
			if len(candidates) >= 1024 {
				clear(candidates)
			}
			set = make(map[string]struct{}, len(names))
			candidates[view] = set
		}
		for _, name := range names {
			if len(set) >= 4096 {
				break
			}
			set[name] = struct{}{}
		}
	}
	options := append(slices.Clone(opts),
		goblade.WithPrecompilerContext(func(src goblade.Source, ctx goblade.PrecompilerContext) (string, error) {
			return lower(src, ctx, recordCandidates)
		}),
		// In GoBlade 0.8, the no-hooks path reuses the caller's frame for
		// includes. Select the normal view-local hook path for captures and
		// record view-data keys so explicit nil bindings survive snapshotting.
		goblade.WithComposer("*", func(vc goblade.ViewContext) (map[string]any, error) {
			view := vc.View
			if view == "<inline>" {
				view = ""
			}
			mu.RLock()
			set := candidates[view]
			var names []string
			if len(set) > 0 {
				names = make([]string, 0, len(set))
				for name := range set {
					names = append(names, name)
				}
			}
			mu.RUnlock()
			if len(names) == 0 {
				return nil, nil
			}
			present := make(map[string]bool, len(names))
			for _, name := range names {
				if _, ok := vc.Lookup(name); ok {
					present[name] = true
				}
			}
			return map[string]any{keysName: present}, nil
		}),
		goblade.WithShare(factoryName+"_box", func(v any) any { return v }),
		goblade.WithShare(factoryName+"_cell", func() *captureCell { return new(captureCell) }),
		goblade.WithShare(factoryName+"_store", func(c *captureCell, v any) any {
			if c != nil {
				c.set = true
				c.val = v
			}
			return v
		}),
		goblade.WithShare(factoryName, func(name, template, file string, firstLine, required, total int, viewKeysAny any, bindings ...any) func(context.Context, ...any) (goblade.HTML, error) {
			viewKeys, _ := viewKeysAny.(map[string]bool)
			snapshot := make(map[string]any, len(bindings)/3)
			for i := 0; i+2 < len(bindings); i += 3 {
				key, ok := bindings[i].(string)
				state, _ := bindings[i+1].(int)
				val := bindings[i+2]
				if !ok {
					continue
				}
				// state: 1 = locally declared in scope, -1 = locally unset, 0 = undeclared locally.
				if val != nil || state > 0 || (state == 0 && viewKeys[key]) {
					snapshot[key] = val
				}
			}
			return func(ctx context.Context, args ...any) (goblade.HTML, error) {
				if len(args) < required {
					return goblade.HTML{}, fmt.Errorf("too few arguments to %s: %d required, %d given", name, required, len(args))
				}
				tree, _ := ctx.Value(callKey{}).(callTree)
				if tree.calls == nil {
					tree.calls = new(atomic.Int32)
				}
				if tree.depth >= maxCallDepth || tree.calls.Add(1) > maxTreeCalls {
					return goblade.HTML{}, &goblade.Error{Kind: goblade.ErrLimit, Message: "capture call limit exceeded"}
				}
				tree.depth++
				ctx = context.WithValue(ctx, callKey{}, tree)
				data := maps.Clone(snapshot)
				data[argumentsName] = args[:min(len(args), total)]
				output, err := engine.RenderString(template, data, goblade.WithContext(ctx), goblade.StrictMissingKeys(true))
				if err != nil {
					return goblade.HTML{}, rebase(err, file, firstLine)
				}
				return goblade.TrustedHTML(strings.TrimPrefix(output, marker)), nil
			}
		}),
	)
	engine = goblade.New(options...)
	return engine
}

// rebase relocates inline diagnostics to the containing template. A named
// view loaded by the body already has its own coordinates.
func rebase(err error, file string, firstLine int) error {
	var detail *goblade.Error
	if !errors.As(err, &detail) || detail.File != "<inline>" || detail.Line == 0 {
		return err
	}
	adjusted := *detail
	adjusted.File = file
	adjusted.Line += firstLine - 1
	adjusted.Stack = slices.Clone(detail.Stack)
	for i, frame := range adjusted.Stack {
		if frame.File == "<inline>" {
			adjusted.Stack[i].File = file
			adjusted.Stack[i].Line += firstLine - 1
		}
	}
	return &adjusted
}
