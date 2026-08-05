// Package config loads and validates the daemon configuration.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the complete daemon configuration.
type Config struct {
	PollInterval      time.Duration `yaml:"poll_interval"`
	CommandTimeout    time.Duration `yaml:"command_timeout"`
	CooldownSamples   int           `yaml:"cooldown_samples"`
	FailureLimit      int           `yaml:"failure_limit"`
	HysteresisCelsius float64       `yaml:"hysteresis_celsius"`
	IPMIToolPath      string        `yaml:"ipmitool_path"`
	Banks             []Bank        `yaml:"banks"`
	Curve             []CurveEntry  `yaml:"curve"`
	AuxiliarySensors  []Auxiliary   `yaml:"auxiliary_sensors"`
}

type Bank struct {
	ID     int    `yaml:"id"`
	Sensor string `yaml:"sensor"`
}

type CurveEntry struct {
	MinTemperature float64  `yaml:"min_temperature"`
	FanValue       FanValue `yaml:"fan_value"`
}

// FanValue accepts either a YAML integer or a string such as "0x12". Quoted
// hexadecimal strings are recommended because they are unambiguous to humans.
type FanValue uint8

func (f *FanValue) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		return fmt.Errorf("fan value must be an integer or hexadecimal string")
	}
	n, err := strconv.ParseUint(strings.TrimSpace(value.Value), 0, 8)
	if err != nil {
		return fmt.Errorf("invalid fan value %q: %w", value.Value, err)
	}
	*f = FanValue(n)
	return nil
}

func (f FanValue) String() string { return fmt.Sprintf("0x%02X", uint8(f)) }

type Auxiliary struct {
	Sensor              string  `yaml:"sensor"`
	CriticalTemperature float64 `yaml:"critical_temperature"`
}

// Load reads and validates a configuration file.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c Config) Validate() error {
	if c.PollInterval <= 0 {
		return fmt.Errorf("poll_interval must be positive")
	}
	if c.CommandTimeout <= 0 {
		return fmt.Errorf("command_timeout must be positive")
	}
	if c.CooldownSamples <= 0 {
		return fmt.Errorf("cooldown_samples must be positive")
	}
	if c.FailureLimit <= 0 {
		return fmt.Errorf("failure_limit must be positive")
	}
	if c.HysteresisCelsius < 0 {
		return fmt.Errorf("hysteresis_celsius must be zero or positive")
	}
	if strings.TrimSpace(c.IPMIToolPath) == "" {
		return fmt.Errorf("ipmitool_path must not be empty")
	}
	if len(c.Banks) == 0 {
		return fmt.Errorf("at least one bank is required")
	}
	bankIDs, sensors := map[int]bool{}, map[string]bool{}
	for _, b := range c.Banks {
		if b.ID <= 0 {
			return fmt.Errorf("bank ID must be positive")
		}
		if strings.TrimSpace(b.Sensor) == "" {
			return fmt.Errorf("bank %d sensor must not be empty", b.ID)
		}
		if bankIDs[b.ID] {
			return fmt.Errorf("duplicate bank ID %d", b.ID)
		}
		if sensors[b.Sensor] {
			return fmt.Errorf("duplicate bank sensor %q", b.Sensor)
		}
		bankIDs[b.ID], sensors[b.Sensor] = true, true
	}
	if len(c.Curve) == 0 {
		return fmt.Errorf("fan curve must not be empty")
	}
	for i, e := range c.Curve {
		if i > 0 && e.MinTemperature <= c.Curve[i-1].MinTemperature {
			return fmt.Errorf("curve temperatures must be strictly increasing")
		}
		if i > 0 && e.FanValue < c.Curve[i-1].FanValue {
			return fmt.Errorf("curve fan values must not decrease")
		}
	}
	for _, a := range c.AuxiliarySensors {
		if strings.TrimSpace(a.Sensor) == "" {
			return fmt.Errorf("auxiliary sensor must not be empty")
		}
		if sensors[a.Sensor] {
			return fmt.Errorf("duplicate sensor %q", a.Sensor)
		}
		sensors[a.Sensor] = true
		if a.CriticalTemperature <= 0 {
			return fmt.Errorf("auxiliary sensor %q critical_temperature must be positive", a.Sensor)
		}
	}
	return nil
}
