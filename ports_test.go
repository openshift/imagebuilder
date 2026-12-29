package imagebuilder

import (
	"reflect"
	"strings"
	"testing"

	docker "github.com/fsouza/go-dockerclient"
)

func TestParsePortSpec(t *testing.T) {
	valid := map[string][]string{
		"80":                  {"80/tcp"},
		"80/":                 {"80/tcp"},
		"80/UDP":              {"80/udp"},
		"80/sctp":             {"80/sctp"},
		"0":                   {"0/tcp"},
		"65535":               {"65535/tcp"},
		"+80":                 {"80/tcp"},
		"00080":               {"80/tcp"},
		"80-80":               {"80/tcp"},
		"8000-8002/udp":       {"8000/udp", "8001/udp", "8002/udp"},
		"65534-65535":         {"65534/tcp", "65535/tcp"},
		"8080:80":             {"80/tcp"},
		"1.2.3.4:8080:80/udp": {"80/udp"},
		"[::1]:8080:80":       {"80/tcp"},
		"8000-8001:80":        {"80/tcp"},
		"8000-8001:9000-9001": {"9000/tcp", "9001/tcp"},
	}
	for spec, expected := range valid {
		t.Run(spec, func(t *testing.T) {
			ports, err := ParsePortSpec(spec)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(ports, expected) {
				t.Errorf("expected %v, got %v", expected, ports)
			}
		})
	}

	invalid := map[string]string{
		"":                    "no port specified",
		"/tcp":                "no port specified",
		"8080:":               "no port specified",
		"abc":                 "invalid containerPort: abc",
		"-80":                 "invalid containerPort: -80",
		"80-":                 "invalid containerPort: 80-",
		"80,443":              "invalid containerPort: 80,443",
		"65536":               "invalid containerPort: 65536",
		"8002-8000":           "invalid containerPort: 8002-8000",
		"80/foo":              "invalid proto: foo",
		"80/tcp/udp":          "invalid proto: tcp/udp",
		"foo:80":              "invalid hostPort: foo",
		"8080:abc":            "invalid containerPort: abc",
		"nohost:8080:80":      "invalid IP address: nohost",
		"1.2.3.4]:8080:80":    "invalid IP address: 1.2.3.4]",
		"[[::1]]:8080:80":     "invalid IP address: [[::1]]",
		"80:8000-8001":        "invalid ranges specified",
		"8000-8001:9000-9002": "invalid ranges specified",
	}
	for spec, expected := range invalid {
		t.Run("invalid "+spec, func(t *testing.T) {
			if _, err := ParsePortSpec(spec); err == nil || !strings.Contains(err.Error(), expected) {
				t.Errorf("expected an error containing %q, got %v", expected, err)
			}
		})
	}
}

func TestExposeInstruction(t *testing.T) {
	tests := []struct {
		name       string
		dockerfile string
		ports      []string
		err        string
	}{
		{name: "two ports", dockerfile: "EXPOSE 80 443/udp", ports: []string{"80/tcp", "443/udp"}},
		{name: "range", dockerfile: "EXPOSE 8000-8002 8001", ports: []string{"8000/tcp", "8001/tcp", "8002/tcp"}},
		{name: "container port only", dockerfile: "EXPOSE 8080:80", ports: []string{"80/tcp"}},
		{name: "same port twice", dockerfile: "EXPOSE 80/udp 80/UDP", ports: []string{"80/udp"}},
		{name: "variable", dockerfile: "ARG P=80\nEXPOSE $P", ports: []string{"80/tcp"}},
		{name: "empty variable", dockerfile: "ARG P\nEXPOSE $P"},
		{name: "empty variable and a port", dockerfile: "ARG P\nEXPOSE $P 80", ports: []string{"80/tcp"}},
		{name: "no argument", dockerfile: "EXPOSE", err: "EXPOSE requires at least one argument"},
		{name: "flag", dockerfile: "EXPOSE --foo 80", err: "EXPOSE does not support any flags"},
		{name: "invalid port", dockerfile: "EXPOSE abc", err: "invalid containerPort: abc"},
		{name: "invalid port in variable", dockerfile: "ARG P=abc\nEXPOSE $P", err: "invalid containerPort: abc"},
		{name: "one of two invalid", dockerfile: "EXPOSE 80 abc", err: "invalid containerPort: abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node, err := ParseDockerfile(strings.NewReader(tt.dockerfile))
			if err != nil {
				t.Fatal(err)
			}
			b := NewBuilder(nil)
			for _, child := range node.Children {
				step := b.Step()
				if err = step.Resolve(child); err != nil {
					break
				}
				if err = b.Run(step, NoopExecutor, false); err != nil {
					break
				}
			}
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("expected an error containing %q, got %v", tt.err, err)
				}
				// An instruction with an invalid port exposes nothing.
				if len(b.RunConfig.ExposedPorts) != 0 {
					t.Errorf("expected no ports, got %v", b.RunConfig.ExposedPorts)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(b.RunConfig.ExposedPorts) != len(tt.ports) {
				t.Errorf("expected ports %v, got %v", tt.ports, b.RunConfig.ExposedPorts)
			}
			for _, port := range tt.ports {
				if _, ok := b.RunConfig.ExposedPorts[docker.Port(port)]; !ok {
					t.Errorf("expected ports %v, got %v", tt.ports, b.RunConfig.ExposedPorts)
				}
			}
		})
	}
}

// A caller can run a step without parsing a Dockerfile line, so Original is empty.
func TestExposeStepWithoutOriginal(t *testing.T) {
	b := NewBuilder(nil)
	if err := b.Run(&Step{Command: "expose", Args: []string{"80"}}, NoopExecutor, false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := b.RunConfig.ExposedPorts["80/tcp"]; !ok {
		t.Errorf("expected port 80/tcp, got %v", b.RunConfig.ExposedPorts)
	}
}
