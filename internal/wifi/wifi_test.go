package wifi

import "testing"

func TestParseProfilerOutput(t *testing.T) {
	data := []byte(`{"SPAirPortDataType":[{"spairport_airport_interfaces":[{"_name":"en0","spairport_current_network_information":{"_name":"Home","spairport_network_rate":600},"spairport_airport_other_local_wireless_networks":[{"_name":"Cafe","spairport_network_channel":"36"},{"_name":"Cafe","spairport_network_channel":"36"},{"_name":"Home","spairport_network_channel":"6"}]}]}]}`)
	status, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if status.Interface != "en0" || status.Current == nil || status.Current.Name != "Home" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if len(status.Nearby) != 2 {
		t.Fatalf("expected duplicate networks to be removed: %+v", status.Nearby)
	}
}
