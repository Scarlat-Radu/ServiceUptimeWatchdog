package alerts

import (
	"crypto/tls"
	"fmt"
	"sync"
	"time"

	"service-watchdog/internal/config"
	"service-watchdog/internal/monitor"

	"gopkg.in/gomail.v2"
)

// AlertManager handles sending alerts when services change status
type AlertManager struct {
	config       *config.Config
	lastAlerts   map[string]time.Time
	mu           sync.RWMutex
	statusChan   chan monitor.StatusChange
	stopChan     chan struct{}
}

// NewAlertManager creates a new alert manager
func NewAlertManager(cfg *config.Config) *AlertManager {
	return &AlertManager{
		config:     cfg,
		lastAlerts: make(map[string]time.Time),
		stopChan:   make(chan struct{}),
	}
}

// Start begins listening for status changes and sending alerts
func (a *AlertManager) Start(mon *monitor.Monitor) {
	a.statusChan = mon.Subscribe()
	go a.run()
}

// Stop stops the alert manager
func (a *AlertManager) Stop() {
	close(a.stopChan)
}

// run processes status changes and sends alerts
func (a *AlertManager) run() {
	for {
		select {
		case <-a.stopChan:
			return
		case change := <-a.statusChan:
			a.processStatusChange(change)
		}
	}
}

// processStatusChange handles a status change event
func (a *AlertManager) processStatusChange(change monitor.StatusChange) {
	if !a.config.Global.Alerts.Enabled {
		return
	}

	// Only alert on service going down
	if change.NewStatus {
		// Service came back up - optionally send recovery alert
		a.sendRecoveryAlert(change)
		return
	}

	// Check if we've recently sent an alert for this service
	key := fmt.Sprintf("%s:%s", change.GroupName, change.Service.Name)

	a.mu.Lock()
	lastAlert, exists := a.lastAlerts[key]
	if exists && time.Since(lastAlert) < a.config.Global.Alerts.AlertInterval {
		a.mu.Unlock()
		return
	}
	a.lastAlerts[key] = time.Now()
	a.mu.Unlock()

	// Send alert
	a.sendDownAlert(change)
}

// sendDownAlert sends an alert when a service goes down
func (a *AlertManager) sendDownAlert(change monitor.StatusChange) {
	if a.config.Global.Alerts.Email.Enabled {
		a.sendEmail(
			fmt.Sprintf("🔴 Service Down: %s", change.Service.Name),
			a.formatDownMessage(change),
		)
	}
}

// sendRecoveryAlert sends an alert when a service recovers
func (a *AlertManager) sendRecoveryAlert(change monitor.StatusChange) {
	if a.config.Global.Alerts.Email.Enabled {
		a.sendEmail(
			fmt.Sprintf("🟢 Service Recovered: %s", change.Service.Name),
			a.formatRecoveryMessage(change),
		)
	}
}

// formatDownMessage formats the alert message for a down service
func (a *AlertManager) formatDownMessage(change monitor.StatusChange) string {
	return fmt.Sprintf(`
Service Alert - Service Down

Service: %s
Group: %s
URL: %s
Status Code: %d
Error: %s
Time: %s

This is an automated alert from Service Watchdog.
`, change.Service.Name, change.GroupName, change.Service.URL,
		change.StatusCode, change.ErrorMsg, change.Timestamp.Format(time.RFC3339))
}

// formatRecoveryMessage formats the alert message for a recovered service
func (a *AlertManager) formatRecoveryMessage(change monitor.StatusChange) string {
	return fmt.Sprintf(`
Service Alert - Service Recovered

Service: %s
Group: %s
URL: %s
Status Code: %d
Time: %s

The service is now responding correctly.

This is an automated alert from Service Watchdog.
`, change.Service.Name, change.GroupName, change.Service.URL,
		change.StatusCode, change.Timestamp.Format(time.RFC3339))
}

// sendEmail sends an email alert
func (a *AlertManager) sendEmail(subject, body string) error {
	emailCfg := a.config.Global.Alerts.Email

	m := gomail.NewMessage()
	m.SetHeader("From", emailCfg.From)
	m.SetHeader("To", emailCfg.To...)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)

	d := gomail.NewDialer(emailCfg.SMTPHost, emailCfg.SMTPPort, emailCfg.Username, emailCfg.Password)

	if emailCfg.UseTLS {
		d.TLSConfig = &tls.Config{
			ServerName: emailCfg.SMTPHost,
		}
	}

	if err := d.DialAndSend(m); err != nil {
		fmt.Printf("Failed to send email alert: %v\n", err)
		return err
	}

	return nil
}

// TestEmailConfig tests the email configuration by sending a test email
func (a *AlertManager) TestEmailConfig() error {
	return a.sendEmail(
		"Service Watchdog - Test Alert",
		"This is a test email from Service Watchdog to verify your email configuration is working correctly.",
	)
}

// GetLastAlertTime returns the last alert time for a service
func (a *AlertManager) GetLastAlertTime(groupName, serviceName string) (time.Time, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	key := fmt.Sprintf("%s:%s", groupName, serviceName)
	t, exists := a.lastAlerts[key]
	return t, exists
}
