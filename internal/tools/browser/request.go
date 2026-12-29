// Purpose: Parse browser requests into a bounded allowlist of native CLI arguments.
// Pattern: Pure browser tool trust boundary.
// Usage: Local preparation validates once; sessions validate again before invoking the helper.
// Related: internal/tools/local/catalog/browser.go, internal/tools/browser/session.go.
package browser

import (
	"mime"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Request struct {
	Path                                  string
	Project                               *os.Root
	Action, URL, Target, Value, Direction string
	View, Selector, Cursor                string
	Width, Height, Pixels, Depth, Limit   int
}

func invalidInput(reason diag.Message) error {
	return fault.Errorf(diag.BrowserInput, diag.Text(reason))
}

func (r Request) Validate() error {

	for _, value := range []string{r.Target, r.Value, r.Selector} {
		if strings.ContainsRune(value, 0) || len(value) > 8192 {
			return invalidInput(diag.BrowserInvalidText)
		}
	}
	for _, value := range []string{r.Target, r.Selector} {
		if strings.HasPrefix(value, "-") {
			return invalidInput(diag.BrowserInvalidSelector)
		}
	}
	if r.Action != "fill" && strings.HasPrefix(r.Value, "-") {
		return invalidInput(diag.BrowserInvalidValue)
	}
	if r.Limit < 0 || r.Limit > 16384 || r.Limit > 0 && r.Limit < 4 {
		return invalidInput(diag.BrowserInvalidBounds)
	}
	if r.Cursor != "" {
		if len(r.Cursor) > 64 || r != (Request{Cursor: r.Cursor, Limit: r.Limit}) {
			return invalidInput(diag.BrowserInvalidResultRead)
		}
		return nil
	}
	if r.View != "" {
		return r.validateView()
	}
	return r.validateAction()
}

func (r Request) validateView() error {
	if r.Action != "" {
		return invalidInput(diag.BrowserMixedInput)
	}
	allowed := Request{View: r.View, Limit: r.Limit}
	switch r.View {
	case "snapshot":
		allowed.Depth = r.Depth
		allowed.Selector = r.Selector
	case "text":
		allowed.Selector = r.Selector
	case "screenshot":
		allowed.Limit = 0
	case "errors":
	default:
		return invalidInput(diag.BrowserUnknownView)
	}
	if r != allowed {
		return invalidInput(diag.BrowserUnexpectedFields)
	}
	if r.Depth < 0 || r.Depth > 12 {
		return invalidInput(diag.BrowserInvalidDepth)
	}
	return nil
}

func (r Request) validateAction() error {
	allowed := Request{Action: r.Action, URL: r.URL}
	switch r.Action {
	case "open":
		allowed.Path, allowed.Project = r.Path, r.Project
	case "click", "hover", "check", "uncheck", "wait":
		allowed.Target = r.Target
	case "fill", "select":
		allowed.Target, allowed.Value = r.Target, r.Value
	case "viewport":
		allowed.Width, allowed.Height = r.Width, r.Height
	case "scroll":
		allowed.Direction, allowed.Pixels = r.Direction, r.Pixels
	case "press":
		allowed.Value = r.Value
	}
	if r != allowed {
		return invalidInput(diag.BrowserUnexpectedFields)
	}
	switch r.Action {
	case "open":
		if r.Path != "" || r.Project != nil {
			if r.URL != "" || r.Project == nil || !visiblePath(r.Path) ||
				!strings.HasPrefix(mime.TypeByExtension(path.Ext(r.Path)), "text/html") {
				return invalidInput(diag.BrowserInvalidURL)
			}
			return nil
		}
		u, err := url.Parse(r.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || len(r.URL) > 8192 {
			return invalidInput(diag.BrowserInvalidURL)
		}
	case "click", "fill", "hover", "select", "check", "uncheck", "wait":
		if r.Target == "" {
			return invalidInput(diag.BrowserMissingTarget)
		}
	case "press":
		if r.Value == "" {
			return invalidInput(diag.BrowserMissingKey)
		}
	case "scroll":
		if r.Direction != "up" && r.Direction != "down" && r.Direction != "left" && r.Direction != "right" {
			return invalidInput(diag.BrowserInvalidDirection)
		}
		if r.Pixels < 0 || r.Pixels > 10000 {
			return invalidInput(diag.BrowserInvalidDistance)
		}
	case "viewport":
		if r.Width < 320 || r.Width > 2560 || r.Height < 240 || r.Height > 1600 {
			return invalidInput(diag.BrowserInvalidViewport)
		}
	case "back", "forward", "reload", "close":
	default:
		return invalidInput(diag.BrowserUnknownAction)
	}
	if r.Action != "open" && r.URL != "" {
		return invalidInput(diag.BrowserUnexpectedURL)
	}
	return nil
}

func (r Request) args() []string {
	if r.View == "snapshot" {
		args := []string{"snapshot", "-c", "-d", strconv.Itoa(r.snapshotDepth())}
		if r.Selector != "" {
			args = append(args, "-s", r.Selector)
		}
		return args
	}
	if r.View == "text" {
		selector := r.Selector
		if selector == "" {
			selector = "body"
		}
		return []string{"get", "text", selector}
	}
	if r.View == "errors" {
		return []string{"errors"}
	}
	switch r.Action {
	case "open":
		return []string{"open", r.URL}
	case "fill":
		return []string{"fill", r.Target, "--", r.Value}
	case "select":
		return []string{"select", r.Target, r.Value}
	case "click", "hover", "check", "uncheck", "wait":
		return []string{r.Action, r.Target}
	case "press":
		return []string{"press", r.Value}
	case "scroll":
		pixels := r.Pixels
		if pixels == 0 {
			pixels = 500
		}
		return []string{"scroll", r.Direction, strconv.Itoa(pixels)}
	case "viewport":
		return []string{"set", "viewport", strconv.Itoa(r.Width), strconv.Itoa(r.Height)}
	default:
		return []string{r.Action}
	}
}

func (r Request) snapshotDepth() int {
	if r.Depth == 0 {
		return 5
	}
	return r.Depth
}

func (r Request) Interaction() bool {
	switch r.Action {
	case "click", "fill", "press", "select", "check", "uncheck", "hover", "back", "forward", "reload":
		return true
	}
	return false
}
