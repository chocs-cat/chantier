package tui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/plugin"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// How long quitting waits for a harness that is installing the plugin, and how
// long before it says so.
const (
	quitLimit = 5 * time.Second
	quitQuiet = 200 * time.Millisecond
)

// maxReport is how much of a harness's own words goes in a report, in columns:
// one for each harness has to fit beside a list.
const maxReport = 160

// jobs is what works on the plugin while the TUI is open, one job at a time.
type jobs struct {
	ctx  context.Context
	stop context.CancelFunc
	// turn holds something while a job runs.
	turn chan struct{}
}

func newJobs() *jobs {
	ctx, stop := context.WithCancel(context.Background())
	return &jobs{ctx: ctx, stop: stop, turn: make(chan struct{}, 1)}
}

// do returns the command that does the work once the job before is done.
func (j *jobs) do(work func(context.Context) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		select {
		case j.turn <- struct{}{}:
			defer func() { <-j.turn }()
		case <-j.ctx.Done():
		}
		if j.ctx.Err() != nil {
			return nil
		}
		return work(j.ctx)
	}
}

// finish stops the jobs. It waits a little for a harness that is installing the
// plugin: past that, the harness goes on by itself, and the next chantier does
// what is left.
func (j *jobs) finish(stdout io.Writer) {
	j.stop()
	select {
	case j.turn <- struct{}{}:
		return
	case <-time.After(quitQuiet):
	}
	_, _ = fmt.Fprintln(stdout, "A harness is still installing chantier's plugin: letting it finish…")
	select {
	case j.turn <- struct{}{}:
	case <-time.After(quitLimit):
	}
}

// refreshedMsg says how the plugin is in the harnesses.
type refreshedMsg struct {
	found plugin.Found
	err   error
}

// refreshPlugin looks for the plugin in the harnesses, and brings an older one
// up to date (DEC-43).
func (m model) refreshPlugin() tea.Cmd {
	return m.jobs.do(func(ctx context.Context) tea.Msg {
		found, err := plugin.Refresh(ctx, m.version, m.dir)
		return refreshedMsg{found, err}
	})
}

// showRefreshed reports what was refreshed and what is wrong, a line for each
// harness.
func (m *model) showRefreshed(msg refreshedMsg) {
	for _, s := range msg.found.Failed {
		line := "Can't check chantier's plugin in " + harness.Title(s.Harness) + ": " + briefly(s.Err) + "."
		if s.Replaceable {
			m.broken = append(m.broken, s.Harness)
			line += " Quit to get the command that installs it again."
		}
		m.report(line)
	}
	m.reportInstalled("Updated", msg.found.Refreshed)
	if msg.err != nil {
		m.report("Can't update chantier's plugin: " + briefly(msg.err) + ".")
	}
}

// reportInstalled reports where the plugin was installed, or updated, and a line
// for each harness where it wasn't.
func (m *model) reportInstalled(did string, results []plugin.Installed) {
	var done []string
	for _, r := range results {
		if r.Err == nil {
			done = append(done, harness.Title(r.Before.Harness))
		}
	}
	if len(done) > 0 {
		m.report(did + " chantier's plugin in " + enumerate(done) + ". Sessions you start from now on have it.")
	}
	for _, r := range results {
		if r.Err != nil {
			m.report("Can't install chantier's plugin in " + harness.Title(r.Before.Harness) + ": " + briefly(r.Err) + ".")
		}
	}
}

// repair returns the command that installs the plugin again where a harness can't
// load it, on a line of its own so that it can be copied (DEC-23), or nothing.
func (m model) repair() string {
	if len(m.broken) == 0 {
		return ""
	}
	return "To install chantier's plugin again, run:\n\n" + m.installCommand(m.broken) + "\n"
}

func (m model) installCommand(harnesses []string) string {
	return home.Command(m.dir, "plugin install "+strings.Join(harnesses, " "))
}

// report shows a line that the user didn't just ask for, once nothing else has
// the screen or the keys.
func (m *model) report(text string) { m.reports = append(m.reports, text) }

// briefly returns the error as one short line that is safe for a terminal,
// without the period it may end with.
func briefly(err error) string {
	return strings.TrimSuffix(ansi.Truncate(sessions.OneLine(err.Error()), maxReport, "…"), ".")
}

// enumerate joins the names as a sentence does.
func enumerate(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// idle says whether the open list is all that has the screen and the keys.
func (m model) idle() bool {
	return m.ready && m.form == nil && m.doomed == nil && m.choice == nil && !m.typesFilter()
}
