package tui

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/plugin"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// The keys that answer the offer. The list has another use for none of them, so
// that a key typed for something else isn't an answer.
var (
	acceptKey = key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "install"))
	laterKey  = key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "not now"))
	neverKey  = key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "don't ask again"))
	offerKeys = []key.Binding{acceptKey, laterKey, neverKey}
)

// offerPause is how long the keyboard has to rest before a key can answer the
// offer: what is typed as it appears, or was typed for an editor that just
// closed, isn't an answer. It is replaced in tests.
var offerPause = 700 * time.Millisecond

// offer is the question whether to install the plugin.
type offer struct {
	// lacking are the harnesses without the plugin. There is no question when
	// there are none.
	lacking []string
	// shown says that the question is on the screen, and ready that a key can
	// answer it.
	shown, ready bool
	// pauses counts the pauses waited for, and tells the last from the others.
	pauses int
	// installing are the harnesses the user accepted it for, until that is done.
	installing []string
	// unsaved says that the user doesn't want to be asked again, and that
	// chantier.toml doesn't say so.
	unsaved bool
}

// pausedMsg says that a pause is over.
type pausedMsg struct{ pause int }

// addedMsg says how installing the plugin went.
type addedMsg struct {
	results []plugin.Installed
	err     error
}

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
	m.offer.lacking = msg.found.Missing
	m.reportInstalled("Updated", msg.found.Refreshed)
	if msg.err != nil {
		m.report("Can't update chantier's plugin: " + briefly(msg.err) + ".")
	}
}

// settleOffer brings the offer in step after a message: it shows only while
// nothing else has the screen or the keys, and takes an answer only after a pause.
func (m *model) settleOffer(msg tea.Msg) tea.Cmd {
	o := &m.offer
	before := o.shown
	o.shown = len(o.lacking) > 0 && m.idle()
	if o.shown != before {
		o.ready = false
		m.layOut()
	}
	_, typed := msg.(tea.KeyPressMsg)
	if !o.shown || o.ready || before && !typed {
		return nil
	}
	o.pauses++
	pause := pausedMsg{o.pauses}
	return tea.Tick(offerPause, func(time.Time) tea.Msg { return pause })
}

// answerOffer acts on a key if it answers the offer.
func (m *model) answerOffer(msg tea.KeyPressMsg) (cmd tea.Cmd, ok bool) {
	if !key.Matches(msg, offerKeys...) || !m.offer.shown || !m.offer.ready {
		return nil, false
	}
	lacking := m.offer.lacking
	m.offer.lacking = nil
	switch {
	case key.Matches(msg, acceptKey):
		m.offer.installing = lacking
		m.notify(m.installingNotice())
		return m.jobs.do(func(ctx context.Context) tea.Msg {
			results, err := plugin.Add(ctx, m.version, lacking)
			return addedMsg{results, err}
		}), true
	case key.Matches(msg, neverKey):
		if err := manifest.StopOffering(m.dir); err != nil {
			m.offer.unsaved = true
			reason := strings.ReplaceAll(err.Error(), filepath.Join(m.dir, manifest.Name), manifest.Name)
			m.notify("Can't save that: " + shorten(reason) + ". Quit to get what to add.")
		} else {
			m.notify("chantier.toml now says not to offer the plugin again.")
		}
	}
	return nil, true
}

func (m model) installingNotice() string {
	return "Installing chantier's plugin in " + titles(m.offer.installing) + "…"
}

// showAdded reports how installing the plugin went.
func (m *model) showAdded(msg addedMsg) {
	if m.notice == m.installingNotice() {
		m.notify("")
	}
	m.offer.installing = nil
	m.reportInstalled("Installed", msg.results)
	switch {
	case msg.err != nil:
		m.report("Can't install chantier's plugin: " + briefly(msg.err) + ".")
	case len(msg.results) == 0:
		m.report("There was nothing left to install: chantier's plugin is there by now.")
	}
}

// offerView is the question, with the keys that answer it.
func (m model) offerView() string {
	question := "chantier's plugin lets you take a note from a session in any directory. " +
		titles(m.offer.lacking) + " " + doesOrDo(m.offer.lacking) + " have it. Install it?"
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.message(question),
		lipgloss.NewStyle().Padding(0, 2).Render(m.tab().list.Help.ShortHelpView(offerKeys)),
	)
}

func doesOrDo(names []string) string {
	if len(names) == 1 {
		return "doesn't"
	}
	return "don't"
}

// titles names the harnesses in a sentence.
func titles(harnesses []string) string {
	names := make([]string, len(harnesses))
	for i, name := range harnesses {
		names[i] = harness.Title(name)
	}
	return enumerate(names)
}

// unanswered returns what is left to do after the user's answer, with what to
// copy on lines of its own (DEC-23), or nothing.
func (m model) unanswered() string {
	if len(m.offer.installing) > 0 {
		return "chantier's plugin may not be installed yet. To make sure, run:\n\n" + m.installCommand(m.offer.installing) + "\n"
	}
	if m.offer.unsaved {
		if saved, err := manifest.Read(m.dir); err != nil || saved.OfferPlugin {
			return "So that chantier doesn't offer its plugin again, this has to be in\n" +
				pathLine(filepath.Join(m.dir, manifest.Name)) + ":\n\n" + manifest.OfferSetting + "\n"
		}
	}
	return ""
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
	return m.ready && !m.away && m.form == nil && m.doomed == nil && m.choice == nil && !m.typesFilter()
}
