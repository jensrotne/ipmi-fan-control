package ipmi

import (
	"reflect"
	"testing"
)

func TestParseTemperaturesX3650Sample(t *testing.T) {
	input := "CPU 1 Temp       | CBh | ok  |  3.1 | 32 degrees C\nCPU 2 Temp       | CCh | ok  |  3.2 | 38 degrees C\nPCI Riser 2 Temp | 3Bh | ns  | 16.2 | No Reading\nPCH Temp | 01h | ok | 1.0 | 54 degrees C\n"
	got, err := ParseTemperatures(input)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"CPU 1 Temp": 32, "CPU 2 Temp": 38, "PCH Temp": 54}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}
func TestParseTemperaturesRejectsPartialAndInvalid(t *testing.T) {
	if _, err := ParseTemperatures("CPU 1 Temp | CBh | ok | 3.1 | No Reading\n"); err == nil {
		t.Fatal("expected error")
	}
	got, err := ParseTemperatures("CPU 1 Temp | CBh | ok | 3.1 | 999 degrees C\nCPU 2 Temp | CCh | ok | 3.2 | 42 degrees C\n")
	if err != nil || len(got) != 1 || got["CPU 2 Temp"] != 42 {
		t.Fatalf("got=%v err=%v", got, err)
	}
}
func TestFanCommandArgs(t *testing.T) {
	got, err := FanCommandArgs(2, 0xff)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"raw", "0x3a", "0x07", "0x02", "0xFF", "0x01"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
	if _, err := FanCommandArgs(0, 1); err == nil {
		t.Fatal("expected invalid bank error")
	}
}
