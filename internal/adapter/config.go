package adapter

import (
	"errors"
	"io"
	"os"
	"regexp"
	"sort"
	"unicode/utf8"
)

const (
	maxConfigBytes = 256 * 1024
	maxMappings    = 256
	maxSummarySize = 512
)

var (
	portableIDPattern = regexp.MustCompile(`^[a-z](?:[a-z0-9-]{0,254}[a-z0-9])?$`)
	alertNamePattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,255}$`)
)

type Config struct {
	Version int                     `json:"version"`
	Source  string                  `json:"source"`
	Alerts  map[string]AlertMapping `json:"alerts"`
}

type AlertMapping struct {
	Subject    string   `json:"subject"`
	Group      string   `json:"group"`
	Summary    string   `json:"summary"`
	Severities []string `json:"severities"`
}

func LoadConfig(path string) (Config, error) {
	data, err := readBoundedFile(path, maxConfigBytes)
	if err != nil {
		return Config{}, errors.New("invalid configuration file")
	}
	var config Config
	if err := decodeExactJSON(data, &config); err != nil {
		return Config{}, errors.New("invalid configuration")
	}
	if err := config.Validate(); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (config Config) Validate() error {
	if config.Version != 1 || !validPortableID(config.Source) {
		return errors.New("invalid configuration")
	}
	if len(config.Alerts) == 0 || len(config.Alerts) > maxMappings {
		return errors.New("invalid configuration")
	}
	for name, mapping := range config.Alerts {
		if !alertNamePattern.MatchString(name) || !validPortableID(mapping.Subject) ||
			!validPortableID(mapping.Group) || !validSummary(mapping.Summary) ||
			!validSeverities(mapping.Severities) {
			return errors.New("invalid configuration")
		}
	}
	return nil
}

func (config Config) AlertNames() []string {
	names := make([]string, 0, len(config.Alerts))
	for name := range config.Alerts {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func validPortableID(value string) bool {
	return len(value) > 0 && len(value) <= 256 && utf8.ValidString(value) &&
		portableIDPattern.MatchString(value)
}

func validSummary(value string) bool {
	return len(value) > 0 && len(value) <= maxSummarySize && utf8.ValidString(value)
}

func validSeverities(values []string) bool {
	if len(values) == 0 || len(values) > 3 {
		return false
	}
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value != "info" && value != "warning" && value != "critical" {
			return false
		}
		if _, exists := seen[value]; exists {
			return false
		}
		seen[value] = struct{}{}
	}
	return true
}

func readBoundedFile(path string, limit int64) ([]byte, error) {
	if path == "" || limit <= 0 {
		return nil, errors.New("invalid file request")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return nil, errors.New("invalid file")
	}
	data := make([]byte, info.Size())
	if _, err := io.ReadFull(file, data); err != nil {
		return nil, err
	}
	return data, nil
}
