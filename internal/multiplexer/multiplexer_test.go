package multiplexer

import "testing"

func TestDetect(t *testing.T) {
	avail := func(name string, ok bool) *MockClient {
		return &MockClient{NameValue: name, AvailableFunc: func() bool { return ok }}
	}

	tests := []struct {
		name    string
		clients []Client
		want    string // "" means nil
	}{
		{name: "no clients", want: ""},
		{name: "none available", clients: []Client{avail("tmux", false), avail("rex", false)}, want: ""},
		{name: "only second available", clients: []Client{avail("tmux", false), avail("rex", true)}, want: "rex"},
		{name: "first available wins", clients: []Client{avail("tmux", true), avail("rex", true)}, want: "tmux"},
		{name: "nil entries skipped", clients: []Client{nil, avail("rex", true)}, want: "rex"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Detect(tt.clients...)
			switch {
			case tt.want == "" && got != nil:
				t.Errorf("Detect() = %q, want nil", got.Name())
			case tt.want != "" && got == nil:
				t.Errorf("Detect() = nil, want %q", tt.want)
			case tt.want != "" && got.Name() != tt.want:
				t.Errorf("Detect() = %q, want %q", got.Name(), tt.want)
			}
		})
	}
}
