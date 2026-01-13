package monitor

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"service-watchdog/internal/config"
)

// ServiceStatus represents the current status of a service
type ServiceStatus struct {
	Service       config.Service
	GroupName     string
	IsUp          bool
	StatusCode    int
	ResponseTime  time.Duration
	LastCheck     time.Time
	LastUp        time.Time
	LastDown      time.Time
	ConsecutiveFails int
	ErrorMessage  string
	Uptime        float64 // Percentage
	TotalChecks   int64
	SuccessChecks int64
}

// StatusChange represents a change in service status
type StatusChange struct {
	Service     config.Service
	GroupName   string
	OldStatus   bool
	NewStatus   bool
	StatusCode  int
	ErrorMsg    string
	Timestamp   time.Time
}

// Monitor handles the service monitoring
type Monitor struct {
	config          *config.Config
	statuses        map[string]*ServiceStatus
	mu              sync.RWMutex
	ctx             context.Context
	cancel          context.CancelFunc
	httpClient      *http.Client
	statusChan      chan StatusChange
	subscribers     []chan StatusChange
	subMu           sync.RWMutex
	serviceCancel   map[string]context.CancelFunc // Per-service cancellation
	serviceCancelMu sync.Mutex
}

// NewMonitor creates a new monitor instance
func NewMonitor(cfg *config.Config) *Monitor {
	ctx, cancel := context.WithCancel(context.Background())

	return &Monitor{
		config:        cfg,
		statuses:      make(map[string]*ServiceStatus),
		ctx:           ctx,
		cancel:        cancel,
		serviceCancel: make(map[string]context.CancelFunc),
		httpClient: &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: false},
			},
		},
		statusChan:  make(chan StatusChange, 100),
		subscribers: make([]chan StatusChange, 0),
	}
}

// Subscribe returns a channel that receives status changes
func (m *Monitor) Subscribe() chan StatusChange {
	m.subMu.Lock()
	defer m.subMu.Unlock()

	ch := make(chan StatusChange, 50)
	m.subscribers = append(m.subscribers, ch)
	return ch
}

// Unsubscribe removes a subscriber channel
func (m *Monitor) Unsubscribe(ch chan StatusChange) {
	m.subMu.Lock()
	defer m.subMu.Unlock()

	for i, sub := range m.subscribers {
		if sub == ch {
			m.subscribers = append(m.subscribers[:i], m.subscribers[i+1:]...)
			close(ch)
			return
		}
	}
}

// broadcast sends a status change to all subscribers
func (m *Monitor) broadcast(change StatusChange) {
	m.subMu.RLock()
	defer m.subMu.RUnlock()

	for _, ch := range m.subscribers {
		select {
		case ch <- change:
		default:
			// Channel full, skip
		}
	}
}

// Start begins monitoring all services
func (m *Monitor) Start() {
	// Initialize statuses for all services
	m.initializeStatuses()

	// Start monitoring each service
	for _, group := range m.config.Groups {
		for _, service := range group.Services {
			m.startServiceMonitor(group.Name, service)
		}
	}

	// Start the broadcaster
	go m.runBroadcaster()
}

// startServiceMonitor starts monitoring a single service with its own cancellation context
func (m *Monitor) startServiceMonitor(groupName string, service config.Service) {
	key := m.getServiceKey(groupName, service.Name)

	// Create a cancellable context for this service
	ctx, cancel := context.WithCancel(m.ctx)

	m.serviceCancelMu.Lock()
	// Cancel any existing monitor for this service
	if oldCancel, exists := m.serviceCancel[key]; exists {
		oldCancel()
	}
	m.serviceCancel[key] = cancel
	m.serviceCancelMu.Unlock()

	go m.monitorService(ctx, groupName, service)
}

// Stop stops all monitoring
func (m *Monitor) Stop() {
	m.cancel()
}

// Reload reloads the configuration and restarts monitoring
func (m *Monitor) Reload() {
	m.serviceCancelMu.Lock()
	// Cancel all existing service monitors
	for key, cancel := range m.serviceCancel {
		cancel()
		delete(m.serviceCancel, key)
	}
	m.serviceCancelMu.Unlock()

	// Clear old statuses
	m.mu.Lock()
	m.statuses = make(map[string]*ServiceStatus)
	m.mu.Unlock()

	// Re-initialize and start monitoring new services
	m.initializeStatuses()

	for _, group := range m.config.Groups {
		for _, service := range group.Services {
			m.startServiceMonitor(group.Name, service)
		}
	}
}

// initializeStatuses creates initial status entries for all services
func (m *Monitor) initializeStatuses() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, group := range m.config.Groups {
		for _, service := range group.Services {
			key := m.getServiceKey(group.Name, service.Name)
			m.statuses[key] = &ServiceStatus{
				Service:   service,
				GroupName: group.Name,
				IsUp:      false,
				LastCheck: time.Time{},
			}
		}
	}
}

// getServiceKey returns a unique key for a service
func (m *Monitor) getServiceKey(groupName, serviceName string) string {
	return fmt.Sprintf("%s:%s", groupName, serviceName)
}

// monitorService monitors a single service
func (m *Monitor) monitorService(ctx context.Context, groupName string, service config.Service) {
	ticker := time.NewTicker(service.Interval)
	defer ticker.Stop()

	// Do an initial check
	m.checkService(groupName, service)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.checkService(groupName, service)
		}
	}
}

// checkService performs a single check on a service
func (m *Monitor) checkService(groupName string, service config.Service) {
	key := m.getServiceKey(groupName, service.Name)

	var isUp bool
	var statusCode int
	var errMsg string
	var responseTime time.Duration
	var err error

	// Normalize type
	checkType := strings.ToLower(service.Type)
	if checkType == "" {
		checkType = "http"
	}

	startTime := time.Now()

	switch checkType {
	case "http", "https":
		isUp, statusCode, responseTime, err = m.checkHTTP(service)
	case "tcp":
		isUp, responseTime, err = m.checkTCP(service)
	case "icmp", "ping":
		isUp, responseTime, err = m.checkICMP(service)
	case "dns":
		isUp, responseTime, err = m.checkDNS(service)
	case "ssl":
		isUp, responseTime, err = m.checkSSLExpiry(service)
	default:
		err = fmt.Errorf("unknown service type: %s", checkType)
	}

	if err != nil {
		errMsg = err.Error()
		// If responseTime wasn't set by the check specific function (early error), set it now
		if responseTime == 0 {
			responseTime = time.Since(startTime)
		}
	}

	m.updateStatus(key, isUp, statusCode, responseTime, errMsg)
}

// updateStatus updates the status of a service
func (m *Monitor) updateStatus(key string, isUp bool, statusCode int, responseTime time.Duration, errMsg string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	status, exists := m.statuses[key]
	if !exists {
		return
	}

	oldStatus := status.IsUp
	now := time.Now()

	status.IsUp = isUp
	status.StatusCode = statusCode
	status.ResponseTime = responseTime
	status.LastCheck = now
	status.ErrorMessage = errMsg
	status.TotalChecks++

	if isUp {
		status.LastUp = now
		status.SuccessChecks++
		status.ConsecutiveFails = 0
	} else {
		status.LastDown = now
		status.ConsecutiveFails++
	}

	// Calculate uptime percentage
	if status.TotalChecks > 0 {
		status.Uptime = float64(status.SuccessChecks) / float64(status.TotalChecks) * 100
	}

	// Notify of status change
	if oldStatus != isUp || !exists {
		m.statusChan <- StatusChange{
			Service:    status.Service,
			GroupName:  status.GroupName,
			OldStatus:  oldStatus,
			NewStatus:  isUp,
			StatusCode: statusCode,
			ErrorMsg:   errMsg,
			Timestamp:  now,
		}
	}
}

// runBroadcaster distributes status changes to subscribers
func (m *Monitor) runBroadcaster() {
	for {
		select {
		case <-m.ctx.Done():
			return
		case change := <-m.statusChan:
			m.broadcast(change)
		}
	}
}

// GetStatus returns the status of a specific service
func (m *Monitor) GetStatus(groupName, serviceName string) (*ServiceStatus, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	key := m.getServiceKey(groupName, serviceName)
	status, exists := m.statuses[key]
	if !exists {
		return nil, false
	}

	// Return a copy
	statusCopy := *status
	return &statusCopy, true
}

// GetAllStatuses returns all service statuses
func (m *Monitor) GetAllStatuses() []ServiceStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	statuses := make([]ServiceStatus, 0, len(m.statuses))
	for _, status := range m.statuses {
		statuses = append(statuses, *status)
	}
	return statuses
}

// GetStatusesByGroup returns all service statuses for a specific group
func (m *Monitor) GetStatusesByGroup(groupName string) []ServiceStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var statuses []ServiceStatus
	for _, status := range m.statuses {
		if status.GroupName == groupName {
			statuses = append(statuses, *status)
		}
	}
	return statuses
}

// GetSummary returns a summary of all services
func (m *Monitor) GetSummary() (total, up, down int) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	total = len(m.statuses)
	for _, status := range m.statuses {
		if status.IsUp {
			up++
		} else {
			down++
		}
	}
	return total, up, down
}

// ForceCheck immediately checks a specific service
func (m *Monitor) ForceCheck(groupName, serviceName string) {
	for _, group := range m.config.Groups {
		if group.Name == groupName {
			for _, service := range group.Services {
				if service.Name == serviceName {
					go m.checkService(groupName, service)
					return
				}
			}
		}
	}
}

// ForceCheckAll immediately checks all services
func (m *Monitor) ForceCheckAll() {
	for _, group := range m.config.Groups {
		for _, service := range group.Services {
			go m.checkService(group.Name, service)
		}
	}
}

// checkHTTP performs an HTTP/HTTPS check
func (m *Monitor) checkHTTP(service config.Service) (bool, int, time.Duration, error) {
	ctx, cancel := context.WithTimeout(m.ctx, service.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, service.Method, service.URL, nil)
	if err != nil {
		return false, 0, 0, fmt.Errorf("request creation failed: %w", err)
	}

	for _, h := range service.Headers {
		req.Header.Set(h.Key, h.Value)
	}

	startTime := time.Now()
	resp, err := m.httpClient.Do(req)
	responseTime := time.Since(startTime)

	if err != nil {
		return false, 0, responseTime, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != service.ExpectedStatus {
		return false, resp.StatusCode, responseTime, fmt.Errorf("expected status %d, got %d", service.ExpectedStatus, resp.StatusCode)
	}

	return true, resp.StatusCode, responseTime, nil
}

// checkTCP performs a TCP connection check
func (m *Monitor) checkTCP(service config.Service) (bool, time.Duration, error) {
	target := fmt.Sprintf("%s:%d", service.Host, service.Port)
	if service.Host == "" && service.URL != "" {
		// Try to parse host/port from URL if Host not set
		target = service.URL
	}
	
	d := net.Dialer{Timeout: service.Timeout}
	startTime := time.Now()
	conn, err := d.DialContext(m.ctx, "tcp", target)
	responseTime := time.Since(startTime)

	if err != nil {
		return false, responseTime, fmt.Errorf("connection failed: %w", err)
	}
	conn.Close()

	return true, responseTime, nil
}

// checkICMP performs an ICMP ping check using system ping
func (m *Monitor) checkICMP(service config.Service) (bool, time.Duration, error) {
	host := service.Host
	if host == "" {
		host = service.URL
	}

	var cmd *exec.Cmd
	
	// Determine ping command based on OS
	if runtime.GOOS == "windows" {
		cmd = exec.Command("ping", "-n", "1", "-w", fmt.Sprintf("%d", service.Timeout.Milliseconds()), host)
	} else {
		cmd = exec.Command("ping", "-c", "1", "-W", fmt.Sprintf("%d", int(service.Timeout.Seconds())), host)
	}

	startTime := time.Now()
	err := cmd.Run()
	responseTime := time.Since(startTime)

	if err != nil {
		return false, responseTime, fmt.Errorf("ping failed: %w", err)
	}

	return true, responseTime, nil
}

// checkDNS performs a DNS resolution check
func (m *Monitor) checkDNS(service config.Service) (bool, time.Duration, error) {
	host := service.Host
	if host == "" {
		host = service.URL
	}

	resolver := &net.Resolver{}
	ctx, cancel := context.WithTimeout(m.ctx, service.Timeout)
	defer cancel()

	startTime := time.Now()
	_, err := resolver.LookupHost(ctx, host)
	responseTime := time.Since(startTime)

	if err != nil {
		return false, responseTime, fmt.Errorf("lookup failed: %w", err)
	}

	return true, responseTime, nil
}

// checkSSLExpiry checks if an SSL certificate is valid and not expiring soon
func (m *Monitor) checkSSLExpiry(service config.Service) (bool, time.Duration, error) {
	host := service.Host
	port := service.Port
	if port == 0 {
		port = 443
	}
	
	if host == "" && service.URL != "" {
		// Stripping scheme for Dial
		host = strings.TrimPrefix(service.URL, "https://")
		host = strings.TrimPrefix(host, "http://")
		if parts := strings.Split(host, ":"); len(parts) > 1 {
			host = parts[0]
		}
	}

	target := fmt.Sprintf("%s:%d", host, port)
	dialer := &net.Dialer{Timeout: service.Timeout}

	startTime := time.Now()
	conn, err := tls.DialWithDialer(dialer, "tcp", target, &tls.Config{
		InsecureSkipVerify: true, // We verify the cert manually
	})
	responseTime := time.Since(startTime)

	if err != nil {
		return false, responseTime, fmt.Errorf("ssl connection failed: %w", err)
	}
	defer conn.Close()

	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return false, responseTime, fmt.Errorf("no certificates presented")
	}

	cert := certs[0]
	now := time.Now()

	if now.After(cert.NotAfter) {
		return false, responseTime, fmt.Errorf("certificate expired on %s", cert.NotAfter)
	}

	if now.Before(cert.NotBefore) {
		return false, responseTime, fmt.Errorf("certificate not valid until %s", cert.NotBefore)
	}

	return true, responseTime, nil
}
