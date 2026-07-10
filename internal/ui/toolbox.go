package ui

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	netinspect "github.com/Rhythmicc/nut/internal/inspect"
	fileserve "github.com/Rhythmicc/nut/internal/serve"
	"github.com/Rhythmicc/nut/internal/wifi"
)

type serverStartedMsg struct {
	server *fileserve.Server
	err    error
}

type inspectFinishedMsg struct {
	result netinspect.Result
	err    error
}

type wifiFinishedMsg struct {
	status wifi.Status
	err    error
}

type toolItem struct {
	id          int
	title       string
	description string
}

var toolItems = []toolItem{
	{0, "Downloads", "Reliable HTTP(S) transfers with an interactive queue"},
	{1, "File server", "Choose a directory and share it locally over HTTP"},
	{2, "Inspect target", "DNS resolution, HTTP metadata, and TLS details"},
	{3, "Wi-Fi", "Current connection and nearby macOS networks"},
}

func (item toolItem) Title() string       { return item.title }
func (item toolItem) Description() string { return item.description }
func (item toolItem) FilterValue() string { return item.title + " " + item.description }

func (m model) updateHome(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			m.cancel()
			return m, tea.Quit
		case "1", "2", "3", "4":
			m.tools.Select(int(msg.String()[0] - '1'))
			return m.openSelectedTool()
		case "enter", "right", "l":
			if !m.tools.SettingFilter() {
				return m.openSelectedTool()
			}
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	}
	var command tea.Cmd
	m.tools, command = m.tools.Update(msg)
	return m, command
}

func (m model) openSelectedTool() (tea.Model, tea.Cmd) {
	m.formErr = ""
	item, ok := m.tools.SelectedItem().(toolItem)
	if !ok {
		return m, nil
	}
	switch item.id {
	case 0:
		return m.openLauncher()
	case 1:
		return m.openServePicker()
	case 2:
		m.screen = screenInspectForm
		return m, m.inspectTarget.Focus()
	case 3:
		m.screen = screenWiFi
		m.loading = true
		m.err = nil
		return m, m.scanWiFi()
	}
	return m, nil
}

func (m model) openHome() (tea.Model, tea.Cmd) {
	m.screen = screenHome
	m.urls.Blur()
	m.directory.Blur()
	m.serveHost.Blur()
	m.servePort.Blur()
	m.inspectTarget.Blur()
	m.formErr = ""
	m.loading = false
	return m, nil
}

func (m model) homeView() tea.View {
	intro := panelStyle.Width(30).Render(
		titleStyle.Render("NETWORK UTILITY TOOLKIT") + "\n\n" +
			dimStyle.Render("A local-first terminal workbench for transfers, sharing, inspection, and Wi-Fi visibility.") +
			"\n\n" + headerStyle.Render("Quick start") + "\n" +
			"1. Select a tool\n2. Complete its focused form\n3. Return here with esc",
	)
	content := m.tools.View()
	if m.width >= 108 {
		content = lipgloss.JoinHorizontal(lipgloss.Top, m.tools.View(), "  ", intro)
	}
	return toolboxView(content)
}

func (m model) openServePicker() (tea.Model, tea.Cmd) {
	m.screen = screenServePicker
	m.formErr = ""
	if m.serveRoot != "" {
		m.picker.CurrentDirectory = m.serveRoot
	}
	return m, m.picker.Init()
}

func (m model) updateServePicker(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			m.cancel()
			return m, tea.Quit
		case "b":
			return m.openHome()
		case "s":
			return m.openServeForm(m.picker.CurrentDirectory)
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	}
	var command tea.Cmd
	m.picker, command = m.picker.Update(msg)
	if selected, directory := m.picker.DidSelectFile(msg); selected {
		return m.openServeForm(directory)
	}
	return m, command
}

func (m model) openServeForm(directory string) (tea.Model, tea.Cmd) {
	m.screen = screenServeForm
	m.serveRoot = directory
	m.serveFocus = 0
	m.servePort.Blur()
	m.formErr = ""
	return m, m.serveHost.Focus()
}

func (m model) updateServeForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	var command tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			m.cancel()
			return m, tea.Quit
		case "esc", "d":
			return m.openServePicker()
		case "tab", "shift+tab":
			if m.serveFocus == 0 {
				m.serveFocus = 1
				m.serveHost.Blur()
				return m, m.servePort.Focus()
			}
			m.serveFocus = 0
			m.servePort.Blur()
			return m, m.serveHost.Focus()
		case "enter":
			address, err := listenAddress(m.serveHost.Value(), m.servePort.Value())
			if err != nil {
				m.formErr = err.Error()
				return m, nil
			}
			m.screen = screenServeRunning
			m.loading = true
			m.formErr = ""
			m.serveHost.Blur()
			m.servePort.Blur()
			return m, func() tea.Msg {
				server, err := fileserve.Start(m.ctx, address, m.serveRoot)
				return serverStartedMsg{server: server, err: err}
			}
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	}
	if m.serveFocus == 0 {
		m.serveHost, command = m.serveHost.Update(msg)
	} else {
		m.servePort, command = m.servePort.Update(msg)
	}
	return m, command
}

func listenAddress(host, port string) (string, error) {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	port = strings.TrimSpace(port)
	if host == "" {
		return "", fmt.Errorf("host is required")
	}
	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return "", fmt.Errorf("port must be an integer from 1 to 65535")
	}
	return net.JoinHostPort(host, port), nil
}

func (m model) updateServeRunning(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case serverStartedMsg:
		m.loading = false
		m.server = msg.server
		m.err = msg.err
	case tea.KeyPressMsg:
		switch msg.String() {
		case "b", "esc":
			m.stopServer()
			return m.openHome()
		case "q", "ctrl+c":
			m.stopServer()
			m.cancel()
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	}
	return m, nil
}

func (m model) stopServer() {
	if m.server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = m.server.Stop(ctx)
}

func (m model) servePickerView() tea.View {
	var builder strings.Builder
	builder.WriteString(titleStyle.Render("FILE SERVER · SELECT DIRECTORY"))
	builder.WriteString("\n")
	builder.WriteString(dimStyle.Render(m.picker.CurrentDirectory))
	builder.WriteString("\n\n")
	builder.WriteString(panelStyle.Render(m.picker.View()))
	builder.WriteString("\n")
	builder.WriteString(dimStyle.Render("enter select highlighted directory · s select current directory · h up · b home"))
	return toolboxView(builder.String())
}

func (m model) serveFormView() tea.View {
	var builder strings.Builder
	builder.WriteString(titleStyle.Render("FILE SERVER · CONNECTION"))
	builder.WriteString("\n\n")
	builder.WriteString(headerStyle.Render("Directory"))
	builder.WriteString("\n")
	builder.WriteString(panelStyle.Render(m.serveRoot))
	builder.WriteString("\n\n")
	builder.WriteString(fieldLabel("Host", m.serveFocus == 0))
	builder.WriteByte('\n')
	builder.WriteString(m.serveHost.View())
	builder.WriteString("\n\n")
	builder.WriteString(fieldLabel("Port", m.serveFocus == 1))
	builder.WriteByte('\n')
	builder.WriteString(m.servePort.View())
	builder.WriteString("\n\n")
	if m.formErr != "" {
		builder.WriteString(errorStyle.Render(m.formErr))
		builder.WriteString("\n\n")
	}
	builder.WriteString(dimStyle.Render("tab switch field · d or esc choose another directory · enter start"))
	return toolboxView(builder.String())
}

func (m model) serveRunningView() tea.View {
	var builder strings.Builder
	builder.WriteString(titleStyle.Render("NUT · File server"))
	builder.WriteString("\n\n")
	if m.loading {
		builder.WriteString("Starting server…")
	} else if m.err != nil {
		builder.WriteString(errorStyle.Render(m.err.Error()))
	} else if m.server != nil {
		builder.WriteString(headerStyle.Render("Serving"))
		builder.WriteString("  ")
		builder.WriteString(m.server.Root())
		builder.WriteString("\n")
		builder.WriteString(headerStyle.Render("URL"))
		builder.WriteString("      ")
		builder.WriteString(titleStyle.Render(m.server.URL()))
	}
	builder.WriteString("\n\n")
	builder.WriteString(dimStyle.Render("b / esc stop and return home · q stop and exit"))
	return toolboxView(builder.String())
}

func (m model) updateInspectForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			m.cancel()
			return m, tea.Quit
		case "esc":
			return m.openHome()
		case "enter":
			target := strings.TrimSpace(m.inspectTarget.Value())
			if target == "" {
				m.formErr = "Enter a hostname or URL."
				return m, nil
			}
			m.inspectTarget.Blur()
			m.screen = screenInspectResult
			m.loading = true
			m.err = nil
			return m, m.inspect(target)
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	}
	var command tea.Cmd
	m.inspectTarget, command = m.inspectTarget.Update(msg)
	return m, command
}

func (m model) inspect(target string) tea.Cmd {
	return func() tea.Msg {
		result, err := netinspect.Run(m.ctx, target)
		return inspectFinishedMsg{result: result, err: err}
	}
}

func (m model) updateInspectResult(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case inspectFinishedMsg:
		m.loading = false
		m.inspectResult = msg.result
		m.err = msg.err
	case tea.KeyPressMsg:
		switch msg.String() {
		case "b", "esc":
			return m.openHome()
		case "r":
			m.loading = true
			m.err = nil
			return m, m.inspect(m.inspectTarget.Value())
		case "q", "ctrl+c":
			m.cancel()
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	}
	return m, nil
}

func (m model) inspectFormView() tea.View {
	var builder strings.Builder
	builder.WriteString(titleStyle.Render("NUT · Inspect target"))
	builder.WriteString("\n\n")
	builder.WriteString(fieldLabel("Hostname or URL", true))
	builder.WriteByte('\n')
	builder.WriteString(m.inspectTarget.View())
	builder.WriteString("\n\n")
	if m.formErr != "" {
		builder.WriteString(errorStyle.Render(m.formErr))
		builder.WriteString("\n\n")
	}
	builder.WriteString(dimStyle.Render("enter inspect · esc home"))
	return toolboxView(builder.String())
}

func (m model) inspectResultView() tea.View {
	var builder strings.Builder
	builder.WriteString(titleStyle.Render("NUT · Inspect target"))
	builder.WriteString("\n\n")
	if m.loading {
		builder.WriteString("Resolving and connecting…")
	} else {
		result := m.inspectResult
		writeValue(&builder, "Target", result.Target)
		writeValue(&builder, "Host", result.Host)
		writeValue(&builder, "Addresses", strings.Join(result.Addresses, ", "))
		writeValue(&builder, "HTTP", result.HTTP.Status)
		writeValue(&builder, "Final URL", result.HTTP.URL)
		writeValue(&builder, "Latency", result.HTTP.Duration.Round(time.Millisecond).String())
		writeValue(&builder, "Server", result.HTTP.Server)
		writeValue(&builder, "Content-Type", result.HTTP.ContentType)
		writeValue(&builder, "TLS", strings.TrimSpace(result.HTTP.TLSVersion+" "+result.HTTP.TLSCipher))
		if !result.HTTP.CertificateEnds.IsZero() {
			writeValue(&builder, "Certificate", result.HTTP.CertificateEnds.Format(time.RFC3339))
		}
		if m.err != nil {
			builder.WriteString("\n")
			builder.WriteString(errorStyle.Render(m.err.Error()))
		}
	}
	builder.WriteString("\n\n")
	builder.WriteString(dimStyle.Render("r refresh · b / esc home · q exit"))
	return toolboxView(builder.String())
}

func (m model) scanWiFi() tea.Cmd {
	return func() tea.Msg {
		status, err := wifi.Scan(m.ctx)
		return wifiFinishedMsg{status: status, err: err}
	}
}

func (m model) updateWiFi(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case wifiFinishedMsg:
		m.loading = false
		m.wifiStatus = msg.status
		m.err = msg.err
	case tea.KeyPressMsg:
		switch msg.String() {
		case "b", "esc":
			return m.openHome()
		case "r":
			m.loading = true
			m.err = nil
			return m, m.scanWiFi()
		case "q", "ctrl+c":
			m.cancel()
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	}
	return m, nil
}

func (m model) wifiView() tea.View {
	var builder strings.Builder
	builder.WriteString(titleStyle.Render("NUT · Wi-Fi"))
	builder.WriteString("\n\n")
	if m.loading {
		builder.WriteString("Scanning Wi-Fi networks…")
	} else if m.err != nil {
		builder.WriteString(errorStyle.Render(m.err.Error()))
	} else {
		writeValue(&builder, "Interface", m.wifiStatus.Interface)
		if m.wifiStatus.Current != nil {
			writeValue(&builder, "Connected", m.wifiStatus.Current.Name)
			writeValue(&builder, "Channel", m.wifiStatus.Current.Channel)
			writeValue(&builder, "Mode", m.wifiStatus.Current.Mode)
			writeValue(&builder, "Signal", m.wifiStatus.Current.Signal)
		}
		builder.WriteString("\n")
		builder.WriteString(headerStyle.Render(fmt.Sprintf("Nearby networks (%d)", len(m.wifiStatus.Nearby))))
		builder.WriteByte('\n')
		limit := min(14, len(m.wifiStatus.Nearby))
		for _, network := range m.wifiStatus.Nearby[:limit] {
			builder.WriteString(fmt.Sprintf("  %-24s %-22s %s\n", truncate(network.Name, 24), truncate(network.Channel, 22), network.Security))
		}
		if len(m.wifiStatus.Nearby) > limit {
			builder.WriteString(dimStyle.Render(fmt.Sprintf("  … %d more", len(m.wifiStatus.Nearby)-limit)))
			builder.WriteByte('\n')
		}
	}
	builder.WriteString("\n")
	builder.WriteString(dimStyle.Render("r rescan · b / esc home · q exit"))
	return toolboxView(builder.String())
}

func writeValue(builder *strings.Builder, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	builder.WriteString(headerStyle.Render(fmt.Sprintf("%-13s", label)))
	builder.WriteString("  ")
	builder.WriteString(value)
	builder.WriteByte('\n')
}

func toolboxView(content string) tea.View {
	view := tea.NewView(appStyle.Render(content))
	view.AltScreen = true
	return view
}
