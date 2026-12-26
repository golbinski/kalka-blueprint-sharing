// Package resolve keeps what plugins said about references and issues: it
// asks them in the background, for the reader only, and never waits.
package resolve

import (
	"context"
	"errors"

	"github.com/golbinski/kalka/internal/plugin"
)

// Direct is Plugins without a plugin: kalka reads the references itself.
type Direct interface{ ReadsItself() }

// ErrNotHere is why a page without plugins opens no other reference.
var ErrNotHere = errors.New("only references to code on github.com can be read here")

// Plugins runs the installed plugins (spec 10); *plugin.Host implements
// it. kalka asks a plugin only for what Capabilities declares.
type Plugins interface {
	Find(scheme string) (string, error)
	Installed() []string
	Capabilities(ctx context.Context, scheme string) (*plugin.Description, error)
	Resolve(ctx context.Context, scheme string, frontmatter map[string]any, refs []plugin.Ref) []plugin.Result
	IssueMeta(ctx context.Context, scheme string, issues []string) ([]plugin.IssueMeta, error)
	Export(ctx context.Context, scheme string, req plugin.ExportRequest) (*plugin.ExportResult, error)
	// Forget drops what is cached about the scheme's plugin.
	Forget(scheme string)
}
