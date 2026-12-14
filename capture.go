package capture

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/bowerbird-si/goblade"
)

const (
	factoryName   = "__goblade_capture"
	argumentsName = "__goblade_capture_arguments"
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

// New builds a GoBlade engine with @capture and @endcapture registered.
// It is the Go equivalent of BladeCaptureDirectiveServiceProvider registering
// the pair with Blade::directive. Pass engine options such as WithLoader to
// configure both the main render and the captured partials.
func New(opts ...goblade.Option) *goblade.Engine {
	var engine *goblade.Engine
	options := append(slices.Clone(opts),
		goblade.WithPrecompilerContext(lower),
		// In GoBlade 0.8, the no-hooks path reuses the caller's frame for
		// includes. Select the normal view-local hook path for captures.
		goblade.WithCreator("", func(goblade.ViewContext) (map[string]any, error) { return nil, nil }),
		goblade.WithShare(factoryName+"_box", func(v any) any { return v }),
		goblade.WithShare(factoryName, func(name, template, file string, firstLine, required, total int, bindings ...any) func(context.Context, ...any) (goblade.HTML, error) {
			snapshot := make(map[string]any, len(bindings)/2)
			for i := 0; i+1 < len(bindings); i += 2 {
				if key, ok := bindings[i].(string); ok && bindings[i+1] != nil {
					snapshot[key] = bindings[i+1]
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
