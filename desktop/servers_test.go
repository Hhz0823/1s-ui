package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestLocalServerInventory(t *testing.T) {
	d := Desk{home: t.TempDir()}
	empty := LocalServer{}
	server := LocalServer{Name: "Test instance", Provider: "Provider", ServiceID: "abc", IP: "192.0.2.5", Region: "US", Currency: "USD", Price: 49.50, Cycle: 30, Expires: "2027-01-09", Website: "https://example.com/service?id=abc"}
	if rows, err := d.LocalServers(); err != nil || len(rows) != 0 {
		t.Fatal("new profile", err)
	}
	rows, err := d.ChangeLocalServer("add", empty, server)
	if err != nil || len(rows) != 1 || rows[0].ID == 0 {
		t.Fatal("add", err)
	}
	saved := rows[0]
	for _, change := range []func(*LocalServer){
		func(s *LocalServer) { s.IP = "192.0.2.99" }, // same provider and service
		func(s *LocalServer) { s.ServiceID = "b"; s.Website = "https://user:password@example.org/" },
		func(s *LocalServer) { s.ServiceID = "b"; s.Website = "javascript:bad" },
		func(s *LocalServer) { s.ServiceID = "b"; s.IP = "host:123" },
		func(s *LocalServer) { s.ServiceID = "b"; s.Expires = "2027-02-29" },
		func(s *LocalServer) { s.ServiceID = "b"; s.ExtraIPs = []string{"invalid"} },
		func(s *LocalServer) { s.ServiceID = "b"; s.ExtraIPs = []string{"::ffff:192.0.2.5"} },
		func(s *LocalServer) { s.ServiceID = "b"; s.ExtraIPs = []string{"2001:db8::8", "2001:0db8::8"} },
		func(s *LocalServer) { s.ServiceID = "b"; s.ExtraIPs = []string{"fe80::2%en0"} },
		func(s *LocalServer) { s.ServiceID = "b"; s.ExtraIPs = make([]string, maxExtraIPs+1) },
	} {
		invalid := server
		change(&invalid)
		if _, err := d.ChangeLocalServer("add", empty, invalid); err == nil {
			t.Fatal("accepted invalid or duplicate record")
		}
	}
	server.ExtraIPs = []string{"192.0.2.9", "2001:0DB8:0:0::12"}
	rows, err = d.ChangeLocalServer("edit", saved, server)
	if err != nil || len(rows) != 1 || rows[0].IP != saved.IP || !slices.Equal(rows[0].ExtraIPs, []string{"192.0.2.9", "2001:db8::12"}) {
		t.Fatal("multi-address inventory", err)
	}
	if _, err = d.ChangeLocalServer("remove", saved, empty); err == nil {
		t.Fatal("lost a concurrent address edit")
	}
	saved = rows[0]
	server.Name = "Updated"
	server.Website = "https://example.com/index.php?/clientarea/services/instance/123/"
	if _, err := d.ChangeLocalServer("edit", saved, server); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ChangeLocalServer("remove", saved, empty); err == nil {
		t.Fatal("stale record removed")
	}
	server.ID = saved.ID
	rows, err = d.LocalServers()
	if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0], server) {
		t.Fatal("reload", err)
	}
	if rows, err = d.ChangeLocalServer("remove", server, empty); err != nil || len(rows) != 0 {
		t.Fatal("remove", err)
	}
	file := filepath.Join(d.home, "servers.json")
	if err := os.WriteFile(file, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ChangeLocalServer("add", empty, server); err == nil {
		t.Fatal("replaced unreadable inventory")
	}
	if raw, err := os.ReadFile(file); err != nil || string(raw) != "broken" {
		t.Fatal("original file changed")
	}
}
