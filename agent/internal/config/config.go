package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HubURL        string
	Token         string
	Interval      time.Duration
	DockerHost    string
	DisableDocker bool
	Hostname      string
	UpdaterSock   string
}

func Load() (*Config, error) {
	hubURL := strings.TrimSpace(os.Getenv("MOENITO_HUB_URL"))
	if hubURL == "" {
		return nil, errors.New("MOENITO_HUB_URL is required (e.g. wss://hub.example.com/ws/agent)")
	}
	token := strings.TrimSpace(os.Getenv("MOENITO_AGENT_TOKEN"))
	if token == "" {
		return nil, errors.New("MOENITO_AGENT_TOKEN is required")
	}

	intervalSec := 10
	if raw := strings.TrimSpace(os.Getenv("MOENITO_INTERVAL_SEC")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 2 && v <= 300 {
			intervalSec = v
		}
	}

	dockerHost := strings.TrimSpace(os.Getenv("MOENITO_DOCKER_HOST"))
	if dockerHost == "" {
		dockerHost = strings.TrimSpace(os.Getenv("DOCKER_HOST"))
	}
	if dockerHost == "" {
		dockerHost = "unix:///var/run/docker.sock"
	}

	disableDocker := strings.EqualFold(strings.TrimSpace(os.Getenv("MOENITO_DISABLE_DOCKER")), "true") ||
		strings.TrimSpace(os.Getenv("MOENITO_DISABLE_DOCKER")) == "1"

	hostname := strings.TrimSpace(os.Getenv("MOENITO_HOSTNAME"))
	if hostname == "" {
		hostname, _ = os.Hostname()
	}

	updaterSock := strings.TrimSpace(os.Getenv("MOENITO_UPDATER_SOCK"))
	if updaterSock == "" {
		updaterSock = "/run/moenito/updater.sock"
	}

	return &Config{
		HubURL:        hubURL,
		Token:         token,
		Interval:      time.Duration(intervalSec) * time.Second,
		DockerHost:    dockerHost,
		DisableDocker: disableDocker,
		Hostname:      hostname,
		UpdaterSock:   updaterSock,
	}, nil
}
