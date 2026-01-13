package editor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"service-watchdog/internal/config"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Editor provides configuration editing functionality
type Editor struct {
	app          *tview.Application
	config       *config.Config
	pages        *tview.Pages
	onSave       func()
	configDir    string
}

// NewEditor creates a new configuration editor
func NewEditor(cfg *config.Config, app *tview.Application, pages *tview.Pages) *Editor {
	return &Editor{
		app:       app,
		config:    cfg,
		pages:     pages,
		configDir: cfg.Global.ConfigDir,
	}
}

// SetOnSave sets the callback to be called when configuration is saved
func (e *Editor) SetOnSave(callback func()) {
	e.onSave = callback
}

// ShowConfigMenu shows the configuration menu
func (e *Editor) ShowConfigMenu() {
	menu := e.createConfigMenu()
	e.pages.AddPage("config-menu", e.centerModal(menu, 50, 15), true, true)
}

// ShowAlertConfig shows the alert configuration editor
func (e *Editor) ShowAlertConfig() {
	form := e.createAlertConfigForm()
	e.pages.AddPage("alert-config", e.centerModal(form, 60, 20), true, true)
}

// ShowServiceGroupEditor shows the service group editor
func (e *Editor) ShowServiceGroupEditor(group *config.ServiceGroup) {
	form := e.createServiceGroupForm(group)
	e.pages.AddPage("service-group", e.centerModal(form, 70, 25), true, true)
}

// ShowNewServiceForm shows the form to add a new service
func (e *Editor) ShowNewServiceForm(group *config.ServiceGroup) {
	form := e.createNewServiceForm(group)
	e.pages.AddPage("new-service", e.centerModal(form, 60, 18), true, true)
}

// createConfigMenu creates the main configuration menu
func (e *Editor) createConfigMenu() *tview.List {
	list := tview.NewList().
		AddItem("Edit Alerts Configuration", "Configure email alerts and notifications", 'a', func() {
			e.pages.RemovePage("config-menu")
			e.ShowAlertConfig()
		}).
		AddItem("Edit Service Groups", "Add/modify service monitoring groups", 's', func() {
			e.pages.RemovePage("config-menu")
			e.showServiceGroupList()
		}).
		AddItem("Create New Service Group", "Create a new service group file", 'n', func() {
			e.pages.RemovePage("config-menu")
			e.showNewServiceGroupForm()
		}).
		AddItem("Open Config Directory", "Open configs folder in file explorer", 'o', func() {
			e.openConfigDirectory()
		}).
		AddItem("Reload Configuration", "Reload all configuration files", 'r', func() {
			e.config.Reload()
			e.pages.RemovePage("config-menu")
		}).
		AddItem("Back", "Return to dashboard", 'q', func() {
			e.pages.RemovePage("config-menu")
		})

	list.SetBorder(true).SetTitle(" Configuration Menu ")
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			e.pages.RemovePage("config-menu")
			return nil
		}
		return event
	})

	return list
}

// createAlertConfigForm creates the alert configuration form
func (e *Editor) createAlertConfigForm() *tview.Form {
	alertCfg := &e.config.Global.Alerts

	form := tview.NewForm().
		AddCheckbox("Enable Alerts", alertCfg.Enabled, func(checked bool) {
			alertCfg.Enabled = checked
		}).
		AddCheckbox("Enable Email Alerts", alertCfg.Email.Enabled, func(checked bool) {
			alertCfg.Email.Enabled = checked
		}).
		AddInputField("SMTP Host", alertCfg.Email.SMTPHost, 40, nil, func(text string) {
			alertCfg.Email.SMTPHost = text
		}).
		AddInputField("SMTP Port", fmt.Sprintf("%d", alertCfg.Email.SMTPPort), 10, nil, func(text string) {
			if port, err := strconv.Atoi(text); err == nil {
				alertCfg.Email.SMTPPort = port
			}
		}).
		AddInputField("Username", alertCfg.Email.Username, 40, nil, func(text string) {
			alertCfg.Email.Username = text
		}).
		AddPasswordField("Password", alertCfg.Email.Password, 40, '*', func(text string) {
			alertCfg.Email.Password = text
		}).
		AddInputField("From Email", alertCfg.Email.From, 40, nil, func(text string) {
			alertCfg.Email.From = text
		}).
		AddInputField("To Emails (comma-separated)", strings.Join(alertCfg.Email.To, ","), 40, nil, func(text string) {
			alertCfg.Email.To = strings.Split(text, ",")
			for i := range alertCfg.Email.To {
				alertCfg.Email.To[i] = strings.TrimSpace(alertCfg.Email.To[i])
			}
		}).
		AddCheckbox("Use TLS", alertCfg.Email.UseTLS, func(checked bool) {
			alertCfg.Email.UseTLS = checked
		}).
		AddCheckbox("Use StartTLS", alertCfg.Email.UseStartTLS, func(checked bool) {
			alertCfg.Email.UseStartTLS = checked
		}).
		AddButton("Save", func() {
			if err := config.SaveGlobalConfig("config.yaml", &e.config.Global); err != nil {
				e.showError(fmt.Sprintf("Failed to save: %v", err))
				return
			}
			if e.onSave != nil {
				e.onSave()
			}
			e.pages.RemovePage("alert-config")
		}).
		AddButton("Cancel", func() {
			e.pages.RemovePage("alert-config")
		})

	form.SetBorder(true).SetTitle(" Alert Configuration ")
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			e.pages.RemovePage("alert-config")
			return nil
		}
		return event
	})

	return form
}

// showServiceGroupList shows the list of service groups to edit
func (e *Editor) showServiceGroupList() {
	list := tview.NewList()

	for i, group := range e.config.Groups {
		idx := i // Capture for closure
		list.AddItem(
			group.Name,
			fmt.Sprintf("%d services - %s", len(group.Services), group.FilePath),
			rune('1'+i),
			func() {
				e.pages.RemovePage("service-group-list")
				e.ShowServiceGroupEditor(&e.config.Groups[idx])
			},
		)
	}

	list.AddItem("Back", "Return to config menu", 'q', func() {
		e.pages.RemovePage("service-group-list")
		e.ShowConfigMenu()
	})

	list.SetBorder(true).SetTitle(" Select Service Group to Edit ")
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			e.pages.RemovePage("service-group-list")
			e.ShowConfigMenu()
			return nil
		}
		return event
	})

	e.pages.AddPage("service-group-list", e.centerModal(list, 60, 15), true, true)
}

// createServiceGroupForm creates the service group editor form
func (e *Editor) createServiceGroupForm(group *config.ServiceGroup) *tview.Flex {
	// Create a list of services
	serviceList := tview.NewList()

	for i, svc := range group.Services {
		idx := i
		serviceList.AddItem(
			svc.Name,
			fmt.Sprintf("%s - Expected: %d", svc.URL, svc.ExpectedStatus),
			0,
			func() {
				e.showEditServiceForm(group, idx)
			},
		)
	}

	serviceList.AddItem("[Add New Service]", "Add a new service to this group", '+', func() {
		e.ShowNewServiceForm(group)
	})

	serviceList.SetBorder(true).SetTitle(fmt.Sprintf(" Services in %s ", group.Name))

	// Group settings form
	settingsForm := tview.NewForm().
		AddInputField("Group Name", group.Name, 30, nil, func(text string) {
			group.Name = text
		}).
		AddInputField("Description", group.Description, 40, nil, func(text string) {
			group.Description = text
		}).
		AddInputField("Default Interval (e.g., 30s, 1m)", group.DefaultInterval.String(), 20, nil, func(text string) {
			if d, err := time.ParseDuration(text); err == nil {
				group.DefaultInterval = d
			}
		}).
		AddButton("Save Group", func() {
			if err := config.SaveServiceGroup(group.FilePath, group); err != nil {
				e.showError(fmt.Sprintf("Failed to save: %v", err))
				return
			}
			e.config.Reload()
			e.pages.RemovePage("service-group")
		}).
		AddButton("Close", func() {
			e.pages.RemovePage("service-group")
		})

	settingsForm.SetBorder(true).SetTitle(" Group Settings ")

	// Layout
	flex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(settingsForm, 10, 0, false).
		AddItem(serviceList, 0, 1, true)

	flex.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			e.pages.RemovePage("service-group")
			return nil
		}
		return event
	})

	return flex
}

// showEditServiceForm shows the form to edit an existing service
func (e *Editor) showEditServiceForm(group *config.ServiceGroup, serviceIdx int) {
	svc := &group.Services[serviceIdx]

	// Helper for type index
	typeOpts := []string{"http", "https", "tcp", "icmp", "dns", "ssl"}
	typeIdx := 0
	for i, t := range typeOpts {
		if strings.EqualFold(svc.Type, t) {
			typeIdx = i
			break
		}
	}

	form := tview.NewForm().
		AddInputField("Name", svc.Name, 30, nil, func(text string) {
			svc.Name = text
		}).
		AddDropDown("Type", typeOpts, typeIdx, func(option string, index int) {
			svc.Type = strings.ToLower(option)
		}).
		AddInputField("URL (HTTP/S only)", svc.URL, 50, nil, func(text string) {
			svc.URL = text
		}).
		AddInputField("Host (TCP/DNS/ICMP/SSL)", svc.Host, 50, nil, func(text string) {
			svc.Host = text
		}).
		AddInputField("Port (TCP/SSL)", fmt.Sprintf("%d", svc.Port), 10, nil, func(text string) {
			if port, err := strconv.Atoi(text); err == nil {
				svc.Port = port
			}
		}).
		AddInputField("Query Type (DNS)", svc.QueryType, 10, nil, func(text string) {
			svc.QueryType = text
		}).
		AddInputField("Expected Status", fmt.Sprintf("%d", svc.ExpectedStatus), 10, nil, func(text string) {
			if status, err := strconv.Atoi(text); err == nil {
				svc.ExpectedStatus = status
			}
		}).
		AddDropDown("Method", []string{"GET", "POST", "HEAD", "PUT", "DELETE"}, 0, func(option string, index int) {
			svc.Method = option
		}).
		AddInputField("Interval (e.g., 30s, 1m)", svc.Interval.String(), 20, nil, func(text string) {
			if d, err := time.ParseDuration(text); err == nil {
				svc.Interval = d
			}
		}).
		AddInputField("Timeout (e.g., 10s)", svc.Timeout.String(), 20, nil, func(text string) {
			if d, err := time.ParseDuration(text); err == nil {
				svc.Timeout = d
			}
		}).
		AddButton("Save", func() {
			if err := config.SaveServiceGroup(group.FilePath, group); err != nil {
				e.showError(fmt.Sprintf("Failed to save: %v", err))
				return
			}
			e.pages.RemovePage("edit-service")
		}).
		AddButton("Delete", func() {
			e.showConfirm("Delete this service?", func() {
				group.Services = append(group.Services[:serviceIdx], group.Services[serviceIdx+1:]...)
				config.SaveServiceGroup(group.FilePath, group)
				e.pages.RemovePage("edit-service")
				e.pages.RemovePage("service-group")
				e.ShowServiceGroupEditor(group)
			})
		}).
		AddButton("Cancel", func() {
			e.pages.RemovePage("edit-service")
		})

	form.SetBorder(true).SetTitle(" Edit Service ")
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			e.pages.RemovePage("edit-service")
			return nil
		}
		return event
	})

	e.pages.AddPage("edit-service", e.centerModal(form, 60, 18), true, true)
}

// createNewServiceForm creates the form to add a new service
func (e *Editor) createNewServiceForm(group *config.ServiceGroup) *tview.Form {
	newService := config.Service{
		Method:         "GET",
		ExpectedStatus: 200,
		Interval:       group.DefaultInterval,
		Timeout:        group.DefaultTimeout,
	}

	// Helper for default type index
	typeOpts := []string{"http", "https", "tcp", "icmp", "dns", "ssl"}

	form := tview.NewForm().
		AddInputField("Name", "", 30, nil, func(text string) {
			newService.Name = text
		}).
		AddDropDown("Type", typeOpts, 0, func(option string, index int) {
			newService.Type = strings.ToLower(option)
		}).
		AddInputField("URL (HTTP/S only)", "", 50, nil, func(text string) {
			newService.URL = text
		}).
		AddInputField("Host (TCP/DNS/ICMP/SSL)", "", 50, nil, func(text string) {
			newService.Host = text
		}).
		AddInputField("Port (TCP/SSL)", "", 10, nil, func(text string) {
			if port, err := strconv.Atoi(text); err == nil {
				newService.Port = port
			}
		}).
		AddInputField("Query Type (DNS)", "", 10, nil, func(text string) {
			newService.QueryType = text
		}).
		AddInputField("Expected Status", "200", 10, nil, func(text string) {
			if status, err := strconv.Atoi(text); err == nil {
				newService.ExpectedStatus = status
			}
		}).
		AddDropDown("Method", []string{"GET", "POST", "HEAD", "PUT", "DELETE"}, 0, func(option string, index int) {
			newService.Method = option
		}).
		AddInputField("Interval (e.g., 30s, 1m)", group.DefaultInterval.String(), 20, nil, func(text string) {
			if d, err := time.ParseDuration(text); err == nil {
				newService.Interval = d
			}
		}).
		AddButton("Add Service", func() {
			if newService.Name == "" {
				e.showError("Name is required")
				return
			}
			// Basic validation
			if newService.URL == "" && newService.Host == "" {
				e.showError("URL or Host is required")
				return
			}
			group.Services = append(group.Services, newService)
			if err := config.SaveServiceGroup(group.FilePath, group); err != nil {
				e.showError(fmt.Sprintf("Failed to save: %v", err))
				return
			}
			e.config.Reload()
			e.pages.RemovePage("new-service")
			e.pages.RemovePage("service-group")
			e.ShowServiceGroupEditor(group)
		}).
		AddButton("Cancel", func() {
			e.pages.RemovePage("new-service")
		})

	form.SetBorder(true).SetTitle(" Add New Service ")
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			e.pages.RemovePage("new-service")
			return nil
		}
		return event
	})

	return form
}

// showNewServiceGroupForm shows the form to create a new service group
func (e *Editor) showNewServiceGroupForm() {
	newGroup := config.ServiceGroup{
		DefaultInterval: 30 * time.Second,
		DefaultTimeout:  10 * time.Second,
	}

	form := tview.NewForm().
		AddInputField("Group Name", "", 30, nil, func(text string) {
			newGroup.Name = text
		}).
		AddInputField("Description", "", 50, nil, func(text string) {
			newGroup.Description = text
		}).
		AddInputField("Filename (without .yaml)", "", 30, nil, func(text string) {
			newGroup.FilePath = filepath.Join(e.configDir, text+".yaml")
		}).
		AddInputField("Default Interval (e.g., 30s)", "30s", 20, nil, func(text string) {
			if d, err := time.ParseDuration(text); err == nil {
				newGroup.DefaultInterval = d
			}
		}).
		AddButton("Create", func() {
			if newGroup.Name == "" {
				e.showError("Group name is required")
				return
			}
			if newGroup.FilePath == "" {
				newGroup.FilePath = filepath.Join(e.configDir, strings.ToLower(strings.ReplaceAll(newGroup.Name, " ", "-"))+".yaml")
			}
			if err := config.SaveServiceGroup(newGroup.FilePath, &newGroup); err != nil {
				e.showError(fmt.Sprintf("Failed to create: %v", err))
				return
			}
			e.config.Reload()
			e.pages.RemovePage("new-group")
			e.ShowServiceGroupEditor(&newGroup)
		}).
		AddButton("Cancel", func() {
			e.pages.RemovePage("new-group")
			e.ShowConfigMenu()
		})

	form.SetBorder(true).SetTitle(" Create New Service Group ")
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			e.pages.RemovePage("new-group")
			e.ShowConfigMenu()
			return nil
		}
		return event
	})

	e.pages.AddPage("new-group", e.centerModal(form, 60, 15), true, true)
}

// showError displays an error message
func (e *Editor) showError(message string) {
	modal := tview.NewModal().
		SetText(message).
		AddButtons([]string{"OK"}).
		SetDoneFunc(func(buttonIndex int, buttonLabel string) {
			e.pages.RemovePage("error")
		})

	e.pages.AddPage("error", modal, true, true)
}

// showConfirm displays a confirmation dialog
func (e *Editor) showConfirm(message string, onConfirm func()) {
	modal := tview.NewModal().
		SetText(message).
		AddButtons([]string{"Yes", "No"}).
		SetDoneFunc(func(buttonIndex int, buttonLabel string) {
			e.pages.RemovePage("confirm")
			if buttonLabel == "Yes" {
				onConfirm()
			}
		})

	e.pages.AddPage("confirm", modal, true, true)
}

// centerModal creates a centered modal layout
func (e *Editor) centerModal(content tview.Primitive, width, height int) *tview.Flex {
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(content, height, 1, true).
			AddItem(nil, 0, 1, false), width, 1, true).
		AddItem(nil, 0, 1, false)
}

// openConfigDirectory opens the config directory in the system file explorer
func (e *Editor) openConfigDirectory() {
	var cmd *exec.Cmd

	absPath, _ := filepath.Abs(e.configDir)

	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", absPath)
	case "darwin":
		cmd = exec.Command("open", absPath)
	default: // Linux and others
		cmd = exec.Command("xdg-open", absPath)
	}

	if err := cmd.Start(); err != nil {
		e.showError(fmt.Sprintf("Failed to open directory: %v", err))
	}
}

// OpenInEditor opens a file in the default system editor
func OpenInEditor(filePath string) error {
	var cmd *exec.Cmd

	editor := os.Getenv("EDITOR")
	if editor == "" {
		switch runtime.GOOS {
		case "windows":
			cmd = exec.Command("notepad", filePath)
		case "darwin":
			cmd = exec.Command("open", "-e", filePath)
		default:
			// Try common editors
			for _, e := range []string{"nano", "vim", "vi"} {
				if _, err := exec.LookPath(e); err == nil {
					cmd = exec.Command(e, filePath)
					break
				}
			}
		}
	} else {
		cmd = exec.Command(editor, filePath)
	}

	if cmd == nil {
		return fmt.Errorf("no suitable editor found")
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}
