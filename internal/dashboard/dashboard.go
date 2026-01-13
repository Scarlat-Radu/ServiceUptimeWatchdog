package dashboard

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"service-watchdog/internal/config"
	"service-watchdog/internal/editor"
	"service-watchdog/internal/monitor"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Dashboard provides a terminal UI for monitoring services
type Dashboard struct {
	app          *tview.Application
	config       *config.Config
	monitor      *monitor.Monitor
	editor       *editor.Editor
	mainFlex     *tview.Flex
	statusTable  *tview.Table
	summaryView  *tview.TextView
	logView      *tview.TextView
	helpView     *tview.TextView
	pages        *tview.Pages
	logs         []string
	maxLogs      int
	stopChan     chan struct{}
	rowToService map[int]*monitor.ServiceStatus // Maps table row to service for selection
}

// NewDashboard creates a new dashboard instance
func NewDashboard(cfg *config.Config, mon *monitor.Monitor) *Dashboard {
	d := &Dashboard{
		app:          tview.NewApplication(),
		config:       cfg,
		monitor:      mon,
		logs:         make([]string, 0),
		maxLogs:      100,
		stopChan:     make(chan struct{}),
		rowToService: make(map[int]*monitor.ServiceStatus),
	}

	d.setupUI()

	// Create editor after UI is set up
	d.editor = editor.NewEditor(cfg, d.app, d.pages)
	d.editor.SetOnSave(func() {
		d.config.Reload()
		d.monitor.Reload()
		d.addLog("[green]Configuration saved and reloaded")
	})

	return d
}

// setupUI initializes the dashboard UI components
func (d *Dashboard) setupUI() {
	// Create pages for different views
	d.pages = tview.NewPages()

	// Main dashboard view
	d.createMainView()

	// Help view
	d.createHelpView()

	// Set up input handling
	d.app.SetInputCapture(d.handleInput)

	d.app.SetRoot(d.pages, true)
}

// createMainView creates the main dashboard view
func (d *Dashboard) createMainView() {
	// Summary panel at top
	d.summaryView = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter)
	d.summaryView.SetBorder(true).SetTitle(" Summary ")

	// Status table
	d.statusTable = tview.NewTable().
		SetBorders(false).
		SetSelectable(true, false).
		SetFixed(1, 0)
	d.statusTable.SetBorder(true).SetTitle(" Services ")

	// Log view at bottom
	d.logView = tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetMaxLines(d.maxLogs)
	d.logView.SetBorder(true).SetTitle(" Activity Log ")

	// Layout
	d.mainFlex = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(d.summaryView, 3, 0, false).
		AddItem(d.statusTable, 0, 3, true).
		AddItem(d.logView, 8, 0, false)

	d.pages.AddPage("main", d.mainFlex, true, true)

	// Set up table header
	d.setupTableHeader()
}

// setupTableHeader sets up the status table header
func (d *Dashboard) setupTableHeader() {
	headers := []string{"Status", "Service", "Response", "Uptime", "Last Check", "Error"}
	for i, header := range headers {
		cell := tview.NewTableCell(header).
			SetTextColor(tcell.ColorYellow).
			SetSelectable(false).
			SetExpansion(1)
		if i == 0 {
			cell.SetExpansion(0)
		}
		d.statusTable.SetCell(0, i, cell)
	}
}

// createHelpView creates the help overlay
func (d *Dashboard) createHelpView() {
	d.helpView = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignLeft)
	d.helpView.SetBorder(true).SetTitle(" Help - Press Escape to close ")

	helpText := `
[yellow]Keyboard Shortcuts:[white]

  [green]q, Ctrl+C[white]  - Quit application
  [green]r[white]          - Refresh all services now
  [green]R[white]          - Reload configuration
  [green]?[white]          - Show this help
  [green]Escape[white]     - Close help/dialogs
  [green]↑/↓[white]        - Navigate services
  [green]Enter[white]      - Force check selected service
  [green]e[white]          - Open config editor menu
  [green]a[white]          - Open alerts configuration
  [green]Tab[white]        - Switch focus between panels

[yellow]Status Icons:[white]

  [green]●[white]  - Service is UP
  [red]●[white]  - Service is DOWN
  [yellow]●[white]  - Service is being checked

[yellow]Configuration:[white]

  Config files are located in the 'configs' directory.
  Each YAML file represents a service group.
  Edit config.yaml for global settings and alerts.
`
	d.helpView.SetText(helpText)

	// Create a centered modal for help
	helpFlex := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(d.helpView, 25, 1, true).
			AddItem(nil, 0, 1, false), 70, 1, true).
		AddItem(nil, 0, 1, false)

	d.pages.AddPage("help", helpFlex, true, false)
}

// handleInput handles keyboard input
func (d *Dashboard) handleInput(event *tcell.EventKey) *tcell.EventKey {
	// Check if we're on a modal page - let it handle its own input
	frontPage, _ := d.pages.GetFrontPage()
	if frontPage != "main" && frontPage != "help" {
		return event
	}

	switch event.Key() {
	case tcell.KeyEscape:
		if frontPage == "help" {
			d.pages.SwitchToPage("main")
			return nil
		}
	case tcell.KeyCtrlC:
		d.app.Stop()
		return nil
	case tcell.KeyEnter:
		// Force check selected service
		row, _ := d.statusTable.GetSelection()
		if status, ok := d.rowToService[row]; ok {
			d.monitor.ForceCheck(status.GroupName, status.Service.Name)
			d.addLog(fmt.Sprintf("Force checking %s/%s", status.GroupName, status.Service.Name))
		}
		return nil
	}

	switch event.Rune() {
	case 'q':
		d.app.Stop()
		return nil
	case 'r':
		d.monitor.ForceCheckAll()
		d.addLog("Refreshing all services...")
		return nil
	case 'R':
		if err := d.config.Reload(); err != nil {
			d.addLog(fmt.Sprintf("[red]Config reload failed: %v", err))
		} else {
			d.monitor.Reload()
			d.addLog("[green]Configuration reloaded")
		}
		return nil
	case '?':
		d.pages.SwitchToPage("help")
		return nil
	case 'e':
		d.editor.ShowConfigMenu()
		return nil
	case 'a':
		d.editor.ShowAlertConfig()
		return nil
	}

	return event
}

// Run starts the dashboard
func (d *Dashboard) Run() error {
	// Start status change listener
	go d.listenForChanges()

	// Start refresh loop
	go d.refreshLoop()

	// Run the application
	return d.app.Run()
}

// Stop stops the dashboard
func (d *Dashboard) Stop() {
	close(d.stopChan)
	d.app.Stop()
}

// refreshLoop periodically updates the dashboard
func (d *Dashboard) refreshLoop() {
	ticker := time.NewTicker(d.config.Global.Dashboard.RefreshRate)
	defer ticker.Stop()

	// Initial refresh
	d.refresh()

	for {
		select {
		case <-d.stopChan:
			return
		case <-ticker.C:
			d.app.QueueUpdateDraw(func() {
				d.refresh()
			})
		}
	}
}

// refresh updates all dashboard components
func (d *Dashboard) refresh() {
	d.updateSummary()
	d.updateStatusTable()
}

// updateSummary updates the summary panel
func (d *Dashboard) updateSummary() {
	total, up, down := d.monitor.GetSummary()

	var uptimeColor string
	if down == 0 {
		uptimeColor = "green"
	} else if down < total/2 {
		uptimeColor = "yellow"
	} else {
		uptimeColor = "red"
	}

	summary := fmt.Sprintf(
		"[white]Services: [%s]%d/%d UP[white] | [green]●[white] %d Up | [red]●[white] %d Down | Press [yellow]?[white] for help | [yellow]e[white] for config",
		uptimeColor, up, total, up, down,
	)
	d.summaryView.SetText(summary)
}

// updateStatusTable updates the status table
func (d *Dashboard) updateStatusTable() {
	statuses := d.monitor.GetAllStatuses()

	// Sort by group then name
	sort.Slice(statuses, func(i, j int) bool {
		if statuses[i].GroupName != statuses[j].GroupName {
			return statuses[i].GroupName < statuses[j].GroupName
		}
		return statuses[i].Service.Name < statuses[j].Service.Name
	})

	// Clear the row mapping
	d.rowToService = make(map[int]*monitor.ServiceStatus)

	// Clear existing rows except header
	for i := d.statusTable.GetRowCount() - 1; i > 0; i-- {
		d.statusTable.RemoveRow(i)
	}

	row := 1
	currentGroup := ""

	for i := range statuses {
		status := &statuses[i]

		// Add group header if this is a new group
		if status.GroupName != currentGroup {
			currentGroup = status.GroupName
			// Group header row
			groupCell := tview.NewTableCell(fmt.Sprintf("── %s ──", currentGroup)).
				SetTextColor(tcell.ColorAqua).
				SetSelectable(false).
				SetExpansion(1).
				SetAttributes(tcell.AttrBold)
			d.statusTable.SetCell(row, 0, tview.NewTableCell("").SetSelectable(false))
			d.statusTable.SetCell(row, 1, groupCell)
			for col := 2; col < 6; col++ {
				d.statusTable.SetCell(row, col, tview.NewTableCell("").SetSelectable(false))
			}
			row++
		}

		// Status indicator
		var statusIcon string
		var statusColor tcell.Color
		if status.IsUp {
			statusIcon = " ● "
			statusColor = tcell.ColorGreen
		} else {
			statusIcon = " ● "
			statusColor = tcell.ColorRed
		}
		d.statusTable.SetCell(row, 0, tview.NewTableCell(statusIcon).SetTextColor(statusColor))

		// Service name
		serviceName := status.Service.Name
		if status.Service.Type != "" && status.Service.Type != "http" && status.Service.Type != "https" {
			serviceName = fmt.Sprintf("%s (%s)", serviceName, strings.ToUpper(status.Service.Type))
		}
		d.statusTable.SetCell(row, 1, tview.NewTableCell(serviceName).SetExpansion(1))

		// Response time
		var responseStr string
		if status.ResponseTime > 0 {
			responseStr = fmt.Sprintf("%dms", status.ResponseTime.Milliseconds())
		} else {
			responseStr = "-"
		}
		d.statusTable.SetCell(row, 2, tview.NewTableCell(responseStr).SetExpansion(1))

		// Uptime percentage
		uptimeStr := fmt.Sprintf("%.1f%%", status.Uptime)
		uptimeColor := tcell.ColorGreen
		if status.Uptime < 99 {
			uptimeColor = tcell.ColorYellow
		}
		if status.Uptime < 95 {
			uptimeColor = tcell.ColorRed
		}
		d.statusTable.SetCell(row, 3, tview.NewTableCell(uptimeStr).SetTextColor(uptimeColor).SetExpansion(1))

		// Last check
		var lastCheckStr string
		if !status.LastCheck.IsZero() {
			lastCheckStr = formatDuration(time.Since(status.LastCheck))
		} else {
			lastCheckStr = "Never"
		}
		d.statusTable.SetCell(row, 4, tview.NewTableCell(lastCheckStr).SetExpansion(1))

		// Error message (truncated)
		errMsg := status.ErrorMessage
		if len(errMsg) > 40 {
			errMsg = errMsg[:37] + "..."
		}
		errColor := tcell.ColorWhite
		if errMsg != "" {
			errColor = tcell.ColorRed
		}
		d.statusTable.SetCell(row, 5, tview.NewTableCell(errMsg).SetTextColor(errColor).SetExpansion(2))

		// Map this row to the service status
		d.rowToService[row] = status
		row++
	}
}

// listenForChanges listens for status changes and adds them to the log
func (d *Dashboard) listenForChanges() {
	ch := d.monitor.Subscribe()
	defer d.monitor.Unsubscribe(ch)

	for {
		select {
		case <-d.stopChan:
			return
		case change := <-ch:
			var logMsg string
			if change.NewStatus {
				logMsg = fmt.Sprintf("[green]↑[white] %s/%s is UP (status: %d)",
					change.GroupName, change.Service.Name, change.StatusCode)
			} else {
				logMsg = fmt.Sprintf("[red]↓[white] %s/%s is DOWN: %s",
					change.GroupName, change.Service.Name, change.ErrorMsg)
			}
			d.app.QueueUpdateDraw(func() {
				d.addLog(logMsg)
			})
		}
	}
}

// addLog adds a message to the activity log
func (d *Dashboard) addLog(msg string) {
	timestamp := time.Now().Format("15:04:05")
	logEntry := fmt.Sprintf("[gray]%s[white] %s", timestamp, msg)
	d.logs = append(d.logs, logEntry)

	// Trim old logs
	if len(d.logs) > d.maxLogs {
		d.logs = d.logs[len(d.logs)-d.maxLogs:]
	}

	d.logView.SetText(strings.Join(d.logs, "\n"))
	d.logView.ScrollToEnd()
}

// formatDuration formats a duration into a human-readable string
func formatDuration(d time.Duration) string {
	if d < time.Second {
		return "just now"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh ago", int(d.Hours()))
}
