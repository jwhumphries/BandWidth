package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func defaults() Config {
	return Config{
		Addr:     ":8080",
		LogLevel: "info",
		DBPath:   "data/bandwidth.db",
		BaseURL:  "http://localhost:8080",
		SMTPPort: 587,
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		yaml    string
		want    func(*Config)
		wantErr string
	}{
		{
			name: "defaults",
		},
		{
			name: "environment overrides defaults",
			env: map[string]string{
				"BANDWIDTH_PORT":           ":9000",
				"BANDWIDTH_SECURE_COOKIES": "true",
				"BANDWIDTH_LOG_LEVEL":      "debug",
				"BANDWIDTH_DB_PATH":        "/data/bandwidth.db",
				"BANDWIDTH_BASE_URL":       "https://bandwidth.example.com",
				"BANDWIDTH_SMTP_HOST":      "smtp.example.com",
				"BANDWIDTH_SMTP_PORT":      "465",
				"BANDWIDTH_SMTP_USER":      "user",
				"BANDWIDTH_SMTP_PASS":      "pass",
				"BANDWIDTH_SMTP_FROM":      "noreply@example.com",
				"BANDWIDTH_ADMIN_EMAILS":   "a@example.com",
			},
			want: func(c *Config) {
				c.Addr = ":9000"
				c.SecureCookies = true
				c.LogLevel = "debug"
				c.DBPath = "/data/bandwidth.db"
				c.BaseURL = "https://bandwidth.example.com"
				c.SMTPHost = "smtp.example.com"
				c.SMTPPort = 465
				c.SMTPUser = "user"
				c.SMTPPass = "pass"
				c.SMTPFrom = "noreply@example.com"
				c.AdminEmails = "a@example.com"
			},
		},
		{
			name: "yaml file overrides defaults",
			yaml: "db_path: /tmp/x.db\nlog_level: warn\n",
			want: func(c *Config) { c.DBPath = "/tmp/x.db"; c.LogLevel = "warn" },
		},
		{
			name: "environment beats yaml",
			env:  map[string]string{"BANDWIDTH_LOG_LEVEL": "error"},
			yaml: "log_level: warn\n",
			want: func(c *Config) { c.LogLevel = "error" },
		},
		{
			name:    "bad log level",
			env:     map[string]string{"BANDWIDTH_LOG_LEVEL": "loud"},
			wantErr: `log_level "loud"`,
		},
		{
			name:    "empty port",
			yaml:    "port: \"\"\n",
			wantErr: "port is required",
		},
		{
			name:    "empty db path",
			yaml:    "db_path: \"\"\n",
			wantErr: "db_path is required",
		},
		{
			name:    "relative base url",
			env:     map[string]string{"BANDWIDTH_BASE_URL": "bandwidth.example.com"},
			wantErr: "base_url",
		},
		{
			name:    "non-http base url",
			env:     map[string]string{"BANDWIDTH_BASE_URL": "ftp://bandwidth.example.com"},
			wantErr: "base_url",
		},
		{
			name:    "smtp host without from",
			env:     map[string]string{"BANDWIDTH_SMTP_HOST": "smtp.example.com"},
			wantErr: "smtp_host and smtp_from",
		},
		{
			name:    "smtp from without host",
			env:     map[string]string{"BANDWIDTH_SMTP_FROM": "noreply@example.com"},
			wantErr: "smtp_host and smtp_from",
		},
		{
			name:    "smtp port out of range",
			env:     map[string]string{"BANDWIDTH_SMTP_PORT": "70000"},
			wantErr: "smtp_port 70000",
		},
		{
			name:    "smtp port not a number",
			env:     map[string]string{"BANDWIDTH_SMTP_PORT": "smtp"},
			wantErr: "decode config",
		},
		{
			name:    "malformed yaml",
			yaml:    "log_level: [\n",
			wantErr: "read config",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if tt.yaml != "" {
				if err := os.WriteFile("bandwidth.yaml", []byte(tt.yaml), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			got, err := Load("")

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			want := defaults()
			if tt.want != nil {
				tt.want(&want)
			}
			if got != want {
				t.Fatalf("Load = %+v, want %+v", got, want)
			}
		})
	}
}

func TestLoadExplicitFileMustExist(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("Load of a missing --config file succeeded, want an error")
	}
}

func TestLoadExplicitFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.yml")
	if err := os.WriteFile(path, []byte("port: :7000\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":7000" {
		t.Fatalf("Addr = %q, want :7000", cfg.Addr)
	}
}

func TestAdminEmailSet(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want map[string]bool
	}{
		{"empty", "", map[string]bool{}},
		{"single", "admin@example.com", map[string]bool{"admin@example.com": true}},
		{"commas", "a@example.com,b@example.com", map[string]bool{"a@example.com": true, "b@example.com": true}},
		{"extra spaces", " a@example.com , b@example.com ", map[string]bool{"a@example.com": true, "b@example.com": true}},
		{"mixed case", "Admin@Example.COM", map[string]bool{"admin@example.com": true}},
		{"empty entries", "a@example.com,,  ,b@example.com", map[string]bool{"a@example.com": true, "b@example.com": true}},
		{"duplicates", "a@example.com,A@Example.com", map[string]bool{"a@example.com": true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Config{AdminEmails: tt.in}.AdminEmailSet()
			if len(got) != len(tt.want) {
				t.Fatalf("AdminEmailSet(%q) = %v, want %v", tt.in, got, tt.want)
			}
			for email := range tt.want {
				if !got[email] {
					t.Errorf("AdminEmailSet(%q) missing %q, got %v", tt.in, email, got)
				}
			}
		})
	}
}
