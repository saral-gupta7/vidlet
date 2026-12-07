package cli

import (
	"fmt"
	"io"
	"os"

	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/tui"
)

var (
	th      = tui.NewTheme(tui.DefaultTheme, true) // replaced in PersistentPreRun
	stderrW = io.Writer(os.Stderr)
)

func status(format string, a ...any) {
	lipgloss.Fprintln(stderrW, th.Dim.Render(fmt.Sprintf(format, a...)))
}

func success(format string, a ...any) {
	lipgloss.Fprintln(stderrW, th.OK.Render("✓ ")+fmt.Sprintf(format, a...))
}
