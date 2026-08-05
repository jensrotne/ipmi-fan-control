package config

import (
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func valid() Config {
	return Config{PollInterval: time.Second, CommandTimeout: time.Second, CooldownSamples: 2, FailureLimit: 2, HysteresisCelsius: 3, IPMIToolPath: "ipmitool", Banks: []Bank{{ID: 1, Sensor: "CPU 1 Temp"}}, Curve: []CurveEntry{{MinTemperature: 0, FanValue: 0x12}, {MinTemperature: 40, FanValue: 0x30}}}
}
func TestFanValueHexYAML(t *testing.T) {
	var v struct {
		Value FanValue `yaml:"value"`
	}
	if err := yaml.Unmarshal([]byte("value: \"0xff\""), &v); err != nil || v.Value != 255 {
		t.Fatalf("value=%v err=%v", v.Value, err)
	}
}
func TestValidateRejectsUnsafeConfig(t *testing.T) {
	cases := []Config{func() Config { c := valid(); c.Curve[1].MinTemperature = 0; return c }(), func() Config { c := valid(); c.Curve[1].FanValue = 1; return c }(), func() Config { c := valid(); c.Banks = append(c.Banks, c.Banks[0]); return c }(), func() Config { c := valid(); c.PollInterval = 0; return c }()}
	for _, c := range cases {
		if err := c.Validate(); err == nil {
			t.Fatalf("expected invalid: %+v", c)
		}
	}
}
func TestFanValueRejectsOutOfRange(t *testing.T) {
	var v struct {
		Value FanValue `yaml:"value"`
	}
	err := yaml.Unmarshal([]byte("value: 0x100"), &v)
	if err == nil || !strings.Contains(err.Error(), "invalid fan value") {
		t.Fatalf("err=%v", err)
	}
}
