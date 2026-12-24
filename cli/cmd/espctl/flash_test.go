package main

import (
	"strings"
	"testing"
)

func TestFlashPort(t *testing.T) {
	for _, test := range []struct {
		name, explicit, configured, want, wantErr string
		ports                                     []string
	}{
		{name: "explicit overrides environment", explicit: "/dev/ttyUSB1", configured: "/dev/ttyUSB0", want: "/dev/ttyUSB1"},
		{name: "environment", configured: "/dev/ttyUSB0", want: "/dev/ttyUSB0"},
		{name: "one port", ports: []string{"/dev/ttyACM0"}, want: "/dev/ttyACM0"},
		{name: "no ports", wantErr: "no serial ports found"},
		{name: "multiple ports", ports: []string{"/dev/ttyACM0", "/dev/ttyUSB0"}, wantErr: "/dev/ttyACM0, /dev/ttyUSB0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			port, err := flashPort(test.explicit, test.configured, func() ([]string, error) {
				if test.explicit != "" || test.configured != "" {
					t.Fatal("enumerated ports despite explicit configuration")
				}
				return test.ports, nil
			})
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("error %v, want %q", err, test.wantErr)
				}
				return
			}
			if err != nil || port != test.want {
				t.Fatalf("port %q, error %v, want %q", port, err, test.want)
			}
		})
	}
}
