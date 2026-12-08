package main

import "testing"

func TestResolveMode(t *testing.T) {
	tests := []struct {
		name        string
		env         string
		hasKey      bool
		wantMode    string
		wantWarning bool
		wantErr     bool
	}{
		{name: "unset with a key is live", env: "", hasKey: true, wantMode: "live"},
		{name: "unset without a key is off", env: "", hasKey: false, wantMode: "off"},
		{name: "off with a key stays off", env: "off", hasKey: true, wantMode: "off"},
		{name: "off without a key", env: "off", hasKey: false, wantMode: "off"},
		{name: "fail with a key stays fail", env: "fail", hasKey: true, wantMode: "fail"},
		{name: "fail without a key", env: "fail", hasKey: false, wantMode: "fail"},
		{name: "live with a key", env: "live", hasKey: true, wantMode: "live"},
		{name: "live without a key falls back to off with a warning", env: "live", hasKey: false, wantMode: "off", wantWarning: true},
		{name: "unknown mode is an error", env: "bogus", hasKey: true, wantErr: true},
		{name: "mode is case sensitive", env: "LIVE", hasKey: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mode, warning, err := resolveMode(tt.env, tt.hasKey)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("resolveMode(%q, %v) = %q, nil; want an error", tt.env, tt.hasKey, mode)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveMode(%q, %v): %v", tt.env, tt.hasKey, err)
			}
			if mode != tt.wantMode {
				t.Errorf("mode = %q, want %q", mode, tt.wantMode)
			}
			if (warning != "") != tt.wantWarning {
				t.Errorf("warning = %q, want a warning: %v", warning, tt.wantWarning)
			}
		})
	}
}
