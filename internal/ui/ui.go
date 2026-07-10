package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/filepicker"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Rhythmicc/nut/internal/download"
	netinspect "github.com/Rhythmicc/nut/internal/inspect"
	fileserve "github.com/Rhythmicc/nut/internal/serve"
	"github.com/Rhythmicc/nut/internal/wifi"
)

type tickMsg time.Time
type doneMsg struct{ err error }

type screen int

const (
	screenHome screen = iota
	screenLauncher
	screenTransfers
	screenServePicker
	screenServeForm
	screenServeRunning
	screenInspectForm
	screenInspectResult
	screenWiFi
)

type model struct {
	ctx           context.Context
	manager       *download.Manager
	config        download.Config
	progress      progress.Model
	urls          textinput.Model
	directory     textinput.Model
	focus         int
	screen        screen
	cancel        context.CancelFunc
	width         int
	height        int
	done          bool
	err           error
	formErr       string
	tools         list.Model
	picker        filepicker.Model
	serveRoot     string
	serveHost     textinput.Model
	servePort     textinput.Model
	serveFocus    int
	server        *fileserve.Server
	loading       bool
	inspectTarget textinput.Model
	inspectResult netinspect.Result
	wifiStatus    wifi.Status
}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7D56F4"))
	headerStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A8A8A8"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#777777"))
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5F56"))
	appStyle    = lipgloss.NewStyle().Padding(1, 2)
	panelStyle  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#5F5FD7")).Padding(1, 2)
)

func Run(manager *download.Manager) error {
	m := newModel()
	m.manager = manager
	m.screen = screenTransfers
	return run(m)
}

// RunLauncher opens the toolbox home screen for a bare `nut` invocation.
func RunLauncher(config download.Config) error {
	m := newModel()
	m.config = config
	m.screen = screenHome
	m.directory.SetValue(defaultDirectory(config.Directory))
	return run(m)
}

func newModel() model {
	urls := textinput.New()
	urls.Prompt = ""
	urls.CharLimit = 16 * 1024
	directory := textinput.New()
	directory.Prompt = ""
	directory.Placeholder = "."
	serveHost := textinput.New()
	serveHost.Prompt = ""
	serveHost.SetValue("127.0.0.1")
	servePort := textinput.New()
	servePort.Prompt = ""
	servePort.SetValue("8000")
	inspectTarget := textinput.New()
	inspectTarget.Prompt = ""
	inspectTarget.Placeholder = "https://example.com or example.com"
	picker := filepicker.New()
	picker.DirAllowed = true
	picker.FileAllowed = false
	picker.ShowPermissions = false
	picker.ShowSize = false
	picker.CurrentDirectory = "."

	items := make([]list.Item, 0, len(toolItems))
	for _, item := range toolItems {
		items = append(items, item)
	}
	delegate := list.NewDefaultDelegate()
	delegate.SetSpacing(0)
	tools := list.New(items, delegate, 56, 16)
	tools.Title = "Tools"
	tools.SetShowStatusBar(false)
	tools.SetShowPagination(false)
	tools.Styles.Title = titleStyle.Padding(0, 1)
	return model{
		manager:       download.NewEmptyManager(download.Config{}),
		progress:      progress.New(progress.WithDefaultBlend()),
		urls:          urls,
		directory:     directory,
		tools:         tools,
		picker:        picker,
		serveRoot:     ".",
		serveHost:     serveHost,
		servePort:     servePort,
		inspectTarget: inspectTarget,
		width:         80,
		height:        24,
	}
}

func run(m model) error {
	ctx, cancel := context.WithCancel(context.Background())
	m.ctx = ctx
	m.cancel = cancel
	// The context belongs to transfer cancellation, not to Bubble Tea's own
	// lifecycle. Keeping them separate lets esc/q exit cleanly instead of being
	// reported as a program error.
	program := tea.NewProgram(m)
	final, err := program.Run()
	cancel()
	if err != nil {
		return err
	}
	if result, ok := final.(model); ok {
		return result.err
	}
	return nil
}

func (m model) Init() tea.Cmd {
	if m.screen == screenHome {
		return nil
	}
	if m.screen == screenLauncher {
		return m.urls.Focus()
	}
	commands := []tea.Cmd{tick()}
	if len(m.manager.Tasks()) > 0 {
		commands = append(commands, func() tea.Msg {
			return doneMsg{err: m.manager.Run(m.ctx)}
		})
	}
	return tea.Batch(commands...)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenHome:
		return m.updateHome(msg)
	case screenLauncher:
		return m.updateLauncher(msg)
	case screenServePicker:
		return m.updateServePicker(msg)
	case screenServeForm:
		return m.updateServeForm(msg)
	case screenServeRunning:
		return m.updateServeRunning(msg)
	case screenInspectForm:
		return m.updateInspectForm(msg)
	case screenInspectResult:
		return m.updateInspectResult(msg)
	case screenWiFi:
		return m.updateWiFi(msg)
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			m.cancel()
			return m, tea.Quit
		case "n":
			if m.done {
				return m.openLauncher()
			}
		case "b", "esc":
			if m.done {
				return m.openHome()
			}
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case tickMsg:
		if !m.done {
			return m, tick()
		}
	case doneMsg:
		m.done = true
		m.err = msg.err
	}
	return m, nil
}

func (m model) View() tea.View {
	switch m.screen {
	case screenHome:
		return m.homeView()
	case screenLauncher:
		return m.launcherView()
	case screenServePicker:
		return m.servePickerView()
	case screenServeForm:
		return m.serveFormView()
	case screenServeRunning:
		return m.serveRunningView()
	case screenInspectForm:
		return m.inspectFormView()
	case screenInspectResult:
		return m.inspectResultView()
	case screenWiFi:
		return m.wifiView()
	}
	return m.transfersView()
}

func (m model) transfersView() tea.View {
	var builder strings.Builder
	builder.WriteString(titleStyle.Render("NUT · Network Utility Toolkit"))
	builder.WriteString("\n\n")

	snapshots := m.manager.Snapshots()
	percent, downloaded, total, speed := aggregate(snapshots)
	builder.WriteString(m.progress.ViewAs(percent))
	builder.WriteString(fmt.Sprintf("\n%s downloaded · %s/s", formatBytes(downloaded), formatBytes(int64(speed))))
	if total > 0 {
		builder.WriteString(fmt.Sprintf(" of %s", formatBytes(total)))
	}
	builder.WriteString("\n\n")
	builder.WriteString(headerStyle.Render(fmt.Sprintf("%-3s %-24s %-13s %10s  %s", "#", "FILE", "STATUS", "PROGRESS", "SPEED / ERROR")))
	builder.WriteByte('\n')

	if len(snapshots) == 0 {
		builder.WriteString(dimStyle.Render("No downloads. Run `nut get URL...` to start one."))
		builder.WriteByte('\n')
	} else {
		for _, snapshot := range snapshots {
			name := truncate(filepath.Base(snapshot.Destination), 24)
			progressText := "—"
			if snapshot.Total > 0 {
				progressText = fmt.Sprintf("%6.1f%%", 100*float64(snapshot.Downloaded)/float64(snapshot.Total))
			}
			detail := formatBytes(int64(snapshot.Speed)) + "/s"
			if snapshot.Error != "" {
				detail = errorStyle.Render(truncate(snapshot.Error, max(16, m.width-60)))
			}
			builder.WriteString(fmt.Sprintf("%-3d %-24s %-13s %10s  %s\n", snapshot.ID, name, snapshot.Status, progressText, detail))
		}
	}

	builder.WriteByte('\n')
	if m.done {
		if m.err != nil {
			builder.WriteString(errorStyle.Render("Finished with errors"))
		} else {
			builder.WriteString("All downloads complete")
		}
		builder.WriteString(dimStyle.Render(" · n new download · b home · q exit"))
	} else {
		builder.WriteString(dimStyle.Render("q / ctrl-c cancel and exit"))
	}

	return toolboxView(builder.String())
}

func (m model) updateLauncher(msg tea.Msg) (tea.Model, tea.Cmd) {
	var commands []tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			if msg.String() == "ctrl+c" {
				m.cancel()
				return m, tea.Quit
			}
			return m.openHome()
		case "tab", "shift+tab":
			if m.focus == 0 {
				m.focus = 1
				m.urls.Blur()
				commands = append(commands, m.directory.Focus())
			} else {
				m.focus = 0
				m.directory.Blur()
				commands = append(commands, m.urls.Focus())
			}
			return m, tea.Batch(commands...)
		case "enter":
			return m.startDownloads()
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	}

	var command tea.Cmd
	if m.focus == 0 {
		m.urls, command = m.urls.Update(msg)
	} else {
		m.directory, command = m.directory.Update(msg)
	}
	return m, command
}

func (m model) startDownloads() (tea.Model, tea.Cmd) {
	urls := splitURLs(m.urls.Value())
	if len(urls) == 0 {
		m.formErr = "Paste at least one HTTP(S) URL."
		return m, nil
	}

	directory, err := expandDirectory(m.directory.Value())
	if err != nil {
		m.formErr = err.Error()
		return m, nil
	}
	config := m.config
	config.Directory = directory
	manager, err := download.NewManager(urls, config)
	if err != nil {
		m.formErr = err.Error()
		return m, nil
	}

	m.urls.Blur()
	m.directory.Blur()
	m.manager = manager
	m.screen = screenTransfers
	m.done = false
	m.err = nil
	m.formErr = ""
	return m, tea.Batch(tick(), func() tea.Msg {
		return doneMsg{err: manager.Run(m.ctx)}
	})
}

func (m model) openLauncher() (tea.Model, tea.Cmd) {
	m.screen = screenLauncher
	m.manager = download.NewEmptyManager(download.Config{})
	m.urls.Reset()
	m.formErr = ""
	m.done = false
	m.err = nil
	m.focus = 0
	m.directory.Blur()
	return m, m.urls.Focus()
}

func (m model) launcherView() tea.View {
	var builder strings.Builder
	builder.WriteString(titleStyle.Render("NUT · Network Utility Toolkit"))
	builder.WriteString("\n\n")
	builder.WriteString(headerStyle.Render("New download"))
	builder.WriteString("\n\n")
	builder.WriteString(fieldLabel("URL(s)", m.focus == 0))
	builder.WriteByte('\n')
	builder.WriteString(m.urls.View())
	builder.WriteString("\n\n")
	builder.WriteString(fieldLabel("Save to", m.focus == 1))
	builder.WriteByte('\n')
	builder.WriteString(m.directory.View())
	builder.WriteString("\n\n")
	if m.formErr != "" {
		builder.WriteString(errorStyle.Render(m.formErr))
		builder.WriteString("\n\n")
	}
	builder.WriteString(dimStyle.Render("Paste multiple URLs separated by spaces or newlines."))
	builder.WriteByte('\n')
	builder.WriteString(dimStyle.Render("tab switch field · enter start · esc home · ctrl-c exit"))

	view := tea.NewView(builder.String())
	view.AltScreen = true
	return view
}

func (m *model) resize(width, height int) {
	m.width = width
	m.height = height
	contentWidth := max(20, width-4)
	m.urls.SetWidth(contentWidth)
	m.directory.SetWidth(contentWidth)
	m.serveHost.SetWidth(contentWidth)
	m.servePort.SetWidth(contentWidth)
	m.inspectTarget.SetWidth(contentWidth)
	m.picker.SetHeight(max(8, height-9))
	m.tools.SetSize(min(64, max(38, width-6)), max(12, height-7))
	barWidth := width - 8
	if barWidth < 20 {
		barWidth = 20
	}
	if barWidth > 100 {
		barWidth = 100
	}
	m.progress.SetWidth(barWidth)
}

func fieldLabel(label string, focused bool) string {
	if focused {
		return titleStyle.Render("› " + label)
	}
	return headerStyle.Render("  " + label)
}

func splitURLs(value string) []string {
	return strings.Fields(value)
}

func defaultDirectory(directory string) string {
	if strings.TrimSpace(directory) == "" {
		return "."
	}
	return directory
}

func expandDirectory(directory string) (string, error) {
	directory = defaultDirectory(strings.TrimSpace(directory))
	if directory != "~" && !strings.HasPrefix(directory, "~/") {
		return directory, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	if directory == "~" {
		return home, nil
	}
	return filepath.Join(home, strings.TrimPrefix(directory, "~/")), nil
}

func tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func aggregate(snapshots []download.Snapshot) (percent float64, downloaded, total int64, speed float64) {
	complete := len(snapshots) > 0
	for _, snapshot := range snapshots {
		downloaded += snapshot.Downloaded
		total += snapshot.Total
		speed += snapshot.Speed
		if snapshot.Status != download.StatusComplete {
			complete = false
		}
	}
	if total > 0 {
		percent = float64(downloaded) / float64(total)
	} else if complete {
		percent = 1
	}
	if percent > 1 {
		percent = 1
	}
	return percent, downloaded, total, speed
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	divisor, exponent := int64(unit), 0
	for n := bytes / unit; n >= unit && exponent < 4; n /= unit {
		divisor *= unit
		exponent++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(divisor), "KMGTPE"[exponent])
}

func truncate(value string, width int) string {
	runes := []rune(value)
	if width < 2 || len(runes) <= width {
		return value
	}
	return string(runes[:width-1]) + "…"
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
