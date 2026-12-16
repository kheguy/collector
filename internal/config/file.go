package config

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"
)

type interval time.Duration

// UnmarshalJSON читает длительность из строки JSON
func (d *interval) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	value, err := time.ParseDuration(text)
	if err == nil {
		*d = interval(value)
	}
	return err
}

// UnmarshalText читает интервал в секундах
func (d *interval) UnmarshalText(text []byte) error {
	if _, err := strconv.ParseInt(string(text), 10, 64); err != nil {
		return err
	}
	value, err := time.ParseDuration(string(text) + "s")
	if err == nil {
		*d = interval(value)
	}
	return err
}

// MarshalText возвращает интервал в секундах для флагов
func (d interval) MarshalText() ([]byte, error) {
	return []byte(strconv.FormatInt(int64(d)/int64(time.Second), 10)), nil
}

func loadConfig(flags *flag.FlagSet, cfg interface{}) error {
	var path string
	flags.StringVar(&path, "c", "", "Config file path")
	flags.StringVar(&path, "config", "", "Config file path")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	if value := os.Getenv("CONFIG"); value != "" {
		path = value
	}
	if path == "" {
		return nil
	}

	overrides := make(map[string]string)
	flags.Visit(func(f *flag.Flag) {
		overrides[f.Name] = f.Value.String()
	})
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("parse config file: %w", err)
	}
	for name, value := range overrides {
		if err := flags.Set(name, value); err != nil {
			return err
		}
	}
	return nil
}
