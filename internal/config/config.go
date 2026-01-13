package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Service represents a single service to monitor
type Service struct {
	Name           string        `yaml:"name"`
	Type           string        `yaml:"type"` // http, tcp, icmp, dns, ssl
	URL            string        `yaml:"url"`
	Host           string        `yaml:"host,omitempty"` // For TCP/ICMP/DNS
	Port           int           `yaml:"port,omitempty"` // For TCP
	QueryType      string        `yaml:"query_type,omitempty"` // For DNS (A, AAAA, CNAME)
	ExpectedStatus int           `yaml:"expected_status"`
	Interval       time.Duration `yaml:"interval,omitempty"`
	Method         string        `yaml:"method,omitempty"`
	Timeout        time.Duration `yaml:"timeout,omitempty"`
	Headers        []Header      `yaml:"headers,omitempty"`
}

// Header represents an HTTP header
type Header struct {
	Key   string `yaml:"key"`
	Value string `yaml:"value"`
}

// ServiceGroup represents a group of services from a single config file
type ServiceGroup struct {
	Name            string        `yaml:"name"`
	Description     string        `yaml:"description,omitempty"`
	DefaultInterval time.Duration `yaml:"default_interval"`
	DefaultTimeout  time.Duration `yaml:"default_timeout,omitempty"`
	Services        []Service     `yaml:"services"`
	FilePath        string        `yaml:"-"`
}

// AlertConfig holds alert configuration
type AlertConfig struct {
	Enabled       bool          `yaml:"enabled"`
	Email         EmailConfig   `yaml:"email"`
	AlertInterval time.Duration `yaml:"alert_interval"` // Minimum time between alerts for the same service
}

// EmailConfig holds email alert settings
type EmailConfig struct {
	Enabled    bool     `yaml:"enabled"`
	SMTPHost   string   `yaml:"smtp_host"`
	SMTPPort   int      `yaml:"smtp_port"`
	Username   string   `yaml:"username"`
	Password   string   `yaml:"password"`
	From       string   `yaml:"from"`
	To         []string `yaml:"to"`
	UseTLS     bool     `yaml:"use_tls"`
	UseStartTLS bool    `yaml:"use_starttls"`
}

// GlobalConfig holds global application settings
type GlobalConfig struct {
	DefaultInterval time.Duration `yaml:"default_interval"`
	DefaultTimeout  time.Duration `yaml:"default_timeout"`
	ConfigDir       string        `yaml:"config_dir"`
	Alerts          AlertConfig   `yaml:"alerts"`
	Dashboard       DashboardConfig `yaml:"dashboard"`
}

// DashboardConfig holds dashboard settings
type DashboardConfig struct {
	RefreshRate    time.Duration `yaml:"refresh_rate"`
	ShowResponseTime bool        `yaml:"show_response_time"`
	ShowLastCheck   bool         `yaml:"show_last_check"`
	CompactMode     bool         `yaml:"compact_mode"`
}

// Config holds the complete application configuration
type Config struct {
	Global   GlobalConfig
	Groups   []ServiceGroup
	mu       sync.RWMutex
	filePath string
}

// DefaultGlobalConfig returns default global configuration
func DefaultGlobalConfig() GlobalConfig {
	return GlobalConfig{
		DefaultInterval: 30 * time.Second,
		DefaultTimeout:  10 * time.Second,
		ConfigDir:       "configs",
		Alerts: AlertConfig{
			Enabled:       false,
			AlertInterval: 5 * time.Minute,
			Email: EmailConfig{
				Enabled:  false,
				SMTPPort: 587,
				UseTLS:   false,
				UseStartTLS: true,
			},
		},
		Dashboard: DashboardConfig{
			RefreshRate:      5 * time.Second,
			ShowResponseTime: true,
			ShowLastCheck:    true,
			CompactMode:      true,
		},
	}
}

// LoadGlobalConfig loads the global configuration from file
func LoadGlobalConfig(path string) (*GlobalConfig, error) {
	config := DefaultGlobalConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Create default config file
			if err := SaveGlobalConfig(path, &config); err != nil {
				return nil, fmt.Errorf("failed to create default config: %w", err)
			}
			return &config, nil
		}
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	return &config, nil
}

// SaveGlobalConfig saves the global configuration to file
func SaveGlobalConfig(path string, config *GlobalConfig) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	data, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// LoadServiceGroup loads a service group from a YAML file
func LoadServiceGroup(path string) (*ServiceGroup, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read service group file: %w", err)
	}

	var group ServiceGroup
	if err := yaml.Unmarshal(data, &group); err != nil {
		return nil, fmt.Errorf("failed to parse service group file: %w", err)
	}

	group.FilePath = path

	// Set defaults
	if group.DefaultInterval == 0 {
		group.DefaultInterval = 30 * time.Second
	}
	if group.DefaultTimeout == 0 {
		group.DefaultTimeout = 10 * time.Second
	}

	// Apply defaults to services
	for i := range group.Services {
		if group.Services[i].Interval == 0 {
			group.Services[i].Interval = group.DefaultInterval
		}
		if group.Services[i].Timeout == 0 {
			group.Services[i].Timeout = group.DefaultTimeout
		}
		if group.Services[i].Type == "" {
			group.Services[i].Type = "http"
		}
		if group.Services[i].Type == "http" || group.Services[i].Type == "https" {
			if group.Services[i].Method == "" {
				group.Services[i].Method = "GET"
			}
			if group.Services[i].ExpectedStatus == 0 {
				group.Services[i].ExpectedStatus = 200
			}
		}
		if group.Services[i].Type == "dns" && group.Services[i].QueryType == "" {
			group.Services[i].QueryType = "A"
		}
	}

	return &group, nil
}

// SaveServiceGroup saves a service group to a YAML file
func SaveServiceGroup(path string, group *ServiceGroup) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	data, err := yaml.Marshal(group)
	if err != nil {
		return fmt.Errorf("failed to marshal service group: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("failed to write service group file: %w", err)
	}

	return nil
}

// LoadAllServiceGroups loads all service groups from a directory
func LoadAllServiceGroups(dir string) ([]ServiceGroup, error) {
	var groups []ServiceGroup

	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create config directory: %w", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read config directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		ext := filepath.Ext(entry.Name())
		if ext != ".yaml" && ext != ".yml" {
			continue
		}

		// Skip the global config file
		if entry.Name() == "config.yaml" || entry.Name() == "alerts.yaml" {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		group, err := LoadServiceGroup(path)
		if err != nil {
			fmt.Printf("Warning: failed to load %s: %v\n", path, err)
			continue
		}

		groups = append(groups, *group)
	}

	return groups, nil
}

// NewConfig creates a new configuration instance
func NewConfig(globalConfigPath string) (*Config, error) {
	global, err := LoadGlobalConfig(globalConfigPath)
	if err != nil {
		return nil, err
	}

	groups, err := LoadAllServiceGroups(global.ConfigDir)
	if err != nil {
		return nil, err
	}

	return &Config{
		Global:   *global,
		Groups:   groups,
		filePath: globalConfigPath,
	}, nil
}

// Reload reloads all configuration from files
func (c *Config) Reload() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	global, err := LoadGlobalConfig(c.filePath)
	if err != nil {
		return err
	}

	groups, err := LoadAllServiceGroups(global.ConfigDir)
	if err != nil {
		return err
	}

	c.Global = *global
	c.Groups = groups
	return nil
}

// GetAllServices returns all services from all groups
func (c *Config) GetAllServices() []Service {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var services []Service
	for _, group := range c.Groups {
		services = append(services, group.Services...)
	}
	return services
}

// GetServiceCount returns the total number of services
func (c *Config) GetServiceCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	count := 0
	for _, group := range c.Groups {
		count += len(group.Services)
	}
	return count
}
