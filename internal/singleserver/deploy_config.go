package singleserver

import (
	"bytes"
	"os"
	"runtime"

	"gopkg.in/yaml.v3"
)

type kamalDeployConfig struct {
	Service       string                 `yaml:"service"`
	Image         string                 `yaml:"image"`
	Servers       map[string]kamalServer `yaml:"servers"`
	SSH           kamalSSH               `yaml:"ssh"`
	Registry      kamalRegistry          `yaml:"registry"`
	Builder       kamalBuilder           `yaml:"builder"`
	Proxy         kamalProxy             `yaml:"proxy"`
	Env           *kamalEnv              `yaml:"env,omitempty"`
	Volumes       []string               `yaml:"volumes,omitempty"`
	DeployTimeout int                    `yaml:"deploy_timeout"`
	DrainTimeout  int                    `yaml:"drain_timeout"`
	// RetainContainers is only set when post-deploy cleanup is on, so apps
	// without it keep Kamal's default retention.
	RetainContainers int `yaml:"retain_containers,omitempty"`
}

type kamalServer struct {
	Hosts   []string           `yaml:"hosts"`
	Options kamalServerOptions `yaml:"options"`
}

type kamalServerOptions struct {
	Memory      string `yaml:"memory,omitempty"`
	Reservation string `yaml:"memory-reservation,omitempty"`
	Init        bool   `yaml:"init"`
	StopTimeout int    `yaml:"stop-timeout"`
}

type kamalSSH struct {
	User string   `yaml:"user"`
	Keys []string `yaml:"keys"`
}

type kamalRegistry struct {
	Server   string `yaml:"server"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type kamalBuilder struct {
	Dockerfile string `yaml:"dockerfile,omitempty"`
	Arch       string `yaml:"arch"`
	Local      bool   `yaml:"local"`
	Driver     string `yaml:"driver"`
	Context    string `yaml:"context"`
}

type kamalProxy struct {
	Hosts          []string              `yaml:"hosts,omitempty"`
	AppPort        int                   `yaml:"app_port"`
	SSL            bool                  `yaml:"ssl"`
	ForwardHeaders bool                  `yaml:"forward_headers"`
	Healthcheck    kamalProxyHealthcheck `yaml:"healthcheck"`
	Run            kamalProxyRun         `yaml:"run"`
}

type kamalProxyRun struct {
	BindIPs []string `yaml:"bind_ips"`
}

type kamalProxyHealthcheck struct {
	Path     string `yaml:"path"`
	Interval int    `yaml:"interval"`
	Timeout  int    `yaml:"timeout"`
}

type kamalEnv struct {
	Clear  map[string]string `yaml:"clear,omitempty"`
	Secret []string          `yaml:"secret,omitempty"`
}

func GeneratedDeployYAML(app AppConfig) ([]byte, error) {
	if err := app.Normalize(); err != nil {
		return nil, err
	}

	config := kamalDeployConfig{
		Service: app.Name,
		Image:   app.Name,
		Servers: map[string]kamalServer{
			"web": {
				Hosts: []string{"127.0.0.1"},
				Options: kamalServerOptions{
					Init:        true,
					StopTimeout: 1,
				},
			},
		},
		SSH: kamalSSH{
			User: "deploy",
			Keys: []string{"/root/.ssh/id_ed25519"},
		},
		Registry: kamalRegistry{
			Server:   "127.0.0.1:5555",
			Username: "dummy",
			Password: "dummy",
		},
		Builder: kamalBuilder{
			Arch:    runtime.GOARCH,
			Local:   true,
			Driver:  "docker",
			Context: ".",
		},
		Proxy: kamalProxy{
			Hosts:          app.Hosts,
			AppPort:        app.AppPort,
			SSL:            false,
			ForwardHeaders: true,
			Healthcheck: kamalProxyHealthcheck{
				Path:     app.HealthcheckPath,
				Interval: 1,
				Timeout:  1,
			},
			Run: kamalProxyRun{
				BindIPs: []string{"127.0.0.1"},
			},
		},
		DeployTimeout: 10,
		DrainTimeout:  1,
	}
	if len(app.SecretEnvKeys) > 0 {
		config.Env = &kamalEnv{Secret: app.SecretEnvKeys}
	}
	if app.CleanupAfterDeploy {
		config.RetainContainers = app.RetainContainers
	}
	if app.Storage != nil {
		config.Volumes = []string{app.Storage.Path + ":" + app.Storage.Mount}
	}
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	applyTestLimits(host, &config)

	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(config); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func appWithServerSecrets(app AppConfig) (AppConfig, error) {
	keys, err := appSecretKeys(app.Name)
	if err != nil {
		return AppConfig{}, err
	}
	app.SecretEnvKeys = keys
	return app, nil
}

// Keep this policy local to the small Arm test host. Both apps also use
// Single Server on other hosts.
func applyTestLimits(host string, config *kamalDeployConfig) {
	if host != "agustos-test" {
		return
	}
	web := config.Servers["web"]
	switch config.Service {
	case "iesdesk-test":
		web.Options.Memory, web.Options.Reservation = "1152m", "704m"
		if config.Env == nil {
			config.Env = &kamalEnv{}
		}
		// One queue thread needs three database connections. Rails uses the
		// Puma thread count for the connection pool too.
		config.Env.Clear = map[string]string{"RAILS_MAX_THREADS": "3", "SOLID_QUEUE_CONFIG": "/rails/config/test-server-queue.yml"}
		config.Volumes = append(config.Volumes, "/etc/singleserver/test-server-queue.yml:/rails/config/test-server-queue.yml:ro")
	case "pataraz-test":
		web.Options.Memory, web.Options.Reservation = "768m", "448m"
	default:
		return
	}
	config.Builder.Dockerfile = ".git/singleserver-test.Dockerfile"
	config.Servers["web"] = web
}
