package config

import (
	"encoding/json"
	"regexp"
	"testing"
)

func TestFriendlyNames(t *testing.T) {
	valid := regexp.MustCompile(`^foothold-[a-z]{2,4}-[a-z]{2,4}\.local$`)
	names := make(map[string]bool)
	for _, adj := range adjectives {
		for _, animal := range animals {
			s := Setup{ID: adj + "-" + animal, Password: "ABCDEFGHIJKLMNOP", Country: "US"}
			name := s.LocalName()
			if !valid.MatchString(name) || s.Validate() != nil || names[name] {
				t.Fatalf("invalid or repeated local name %q", name)
			}
			names[name] = true
		}
	}

	s, err := NewSetup("US")
	if err != nil || !names[s.LocalName()] {
		t.Fatal("generated a name outside the word lists", err)
	}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var restored Setup
	if json.Unmarshal(data, &restored) != nil || restored.Validate() != nil || restored.TVAddress() != s.TVAddress() || restored.SSID() != s.SSID() {
		t.Fatal("device was renamed after loading its setup")
	}
}

func TestDeviceIdentity(t *testing.T) {
	s := Setup{ID: "calm-fox", Password: "ABCDEFGHIJKLMNOP", Country: "US"}
	if s.SSID() != "Foothold-calm-fox" || s.Host() != "foothold-calm-fox" || s.TVAddress() != "foothold-calm-fox.local:8096/tv" {
		t.Fatal("inconsistent setup and local names")
	}
	s.ID = "7F2A19"
	if s.Validate() != nil || s.SSID() != "Foothold-7F2A19" || s.TVAddress() != "foothold-7f2a19.local:8096/tv" {
		t.Fatal("renamed a legacy device")
	}
	for _, id := range []string{"", "bad", "bad--id", "very-long-id", "calm-fox.local", "a-verylongname", "calm_fox", "calm-fox\n", "fox';", "x.y-z"} {
		s.ID = id
		if s.Validate() == nil {
			t.Fatalf("accepted invalid name %q", id)
		}
	}
}
