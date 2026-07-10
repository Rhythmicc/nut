package wifi

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"sort"
	"strings"
)

type Status struct {
	Interface string    `json:"interface"`
	Current   *Network  `json:"current,omitempty"`
	Nearby    []Network `json:"nearby"`
}

type Network struct {
	Name     string `json:"name"`
	Channel  string `json:"channel,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Security string `json:"security,omitempty"`
	Signal   string `json:"signal,omitempty"`
	Rate     int    `json:"rate_mbps,omitempty"`
}

type profilerOutput struct {
	Items []profilerItem `json:"SPAirPortDataType"`
}

type profilerItem struct {
	Interfaces []profilerInterface `json:"spairport_airport_interfaces"`
}

type profilerInterface struct {
	Name    string            `json:"_name"`
	Current *profilerNetwork  `json:"spairport_current_network_information"`
	Nearby  []profilerNetwork `json:"spairport_airport_other_local_wireless_networks"`
}

type profilerNetwork struct {
	Name     string `json:"_name"`
	Channel  string `json:"spairport_network_channel"`
	Mode     string `json:"spairport_network_phymode"`
	Security string `json:"spairport_security_mode"`
	Signal   string `json:"spairport_signal_noise"`
	Rate     int    `json:"spairport_network_rate"`
}

func Scan(ctx context.Context) (Status, error) {
	if runtime.GOOS != "darwin" {
		return Status{}, fmt.Errorf("Wi-Fi discovery is currently supported on macOS only")
	}
	command := exec.CommandContext(ctx, "system_profiler", "SPAirPortDataType", "-json")
	output, err := command.Output()
	if err != nil {
		return Status{}, fmt.Errorf("read Wi-Fi information: %w", err)
	}
	return Parse(output)
}

func Parse(data []byte) (Status, error) {
	var document profilerOutput
	if err := json.Unmarshal(data, &document); err != nil {
		return Status{}, fmt.Errorf("decode Wi-Fi information: %w", err)
	}
	for _, item := range document.Items {
		for _, networkInterface := range item.Interfaces {
			status := Status{Interface: networkInterface.Name}
			if networkInterface.Current != nil {
				current := convertNetwork(*networkInterface.Current)
				status.Current = &current
			}
			seen := make(map[string]struct{})
			for _, rawNetwork := range networkInterface.Nearby {
				network := convertNetwork(rawNetwork)
				key := network.Name + "\x00" + network.Channel
				if network.Name == "" {
					continue
				}
				if _, exists := seen[key]; exists {
					continue
				}
				seen[key] = struct{}{}
				status.Nearby = append(status.Nearby, network)
			}
			sort.Slice(status.Nearby, func(i, j int) bool {
				return strings.ToLower(status.Nearby[i].Name) < strings.ToLower(status.Nearby[j].Name)
			})
			return status, nil
		}
	}
	return Status{}, fmt.Errorf("no Wi-Fi interface was reported by system_profiler")
}

func convertNetwork(network profilerNetwork) Network {
	return Network{
		Name:     network.Name,
		Channel:  network.Channel,
		Mode:     network.Mode,
		Security: friendlySecurity(network.Security),
		Signal:   network.Signal,
		Rate:     network.Rate,
	}
}

func friendlySecurity(value string) string {
	value = strings.TrimPrefix(value, "spairport_security_mode_")
	return strings.ReplaceAll(value, "_", " ")
}
