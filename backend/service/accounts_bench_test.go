//go:build !openwrt_lite

package service

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Hhz0823/1s-ui/database/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func BenchmarkInboundBuild(b *testing.B) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		b.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	if err = db.AutoMigrate(&model.Tls{}, &model.Inbound{}, &model.Client{}); err != nil {
		b.Fatal(err)
	}
	for _, engine := range []string{model.CoreTypeSingBox, model.CoreTypeXray} {
		for i := range 48 {
			in := model.Inbound{CoreType: engine, Type: "http", Tag: fmt.Sprintf("%s-%d", engine, i), Options: json.RawMessage(fmt.Sprintf(`{"listen":"127.0.0.1","listen_port":%d}`, 14000+i))}
			if err = db.Create(&in).Error; err != nil {
				b.Fatal(err)
			}
			for j := range 4 {
				id := fmt.Sprintf("a%d-%d", in.Id, j)
				c := model.Client{Name: id, Enable: true, Inbounds: json.RawMessage(fmt.Sprintf("[%d]", in.Id)), Config: json.RawMessage(fmt.Sprintf(`{"http":{"username":%q,"password":"test"}}`, id))}
				if err = db.Create(&c).Error; err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	s := new(InboundService)
	b.ReportAllocs()
	for b.Loop() {
		a, e := s.GetAllConfig(db)
		if e != nil || len(a) != 48 {
			b.Fatalf("sing-box: %d %v", len(a), e)
		}
		x, e := s.GetAllXrayConfig(db)
		if e != nil || len(x) != 48 {
			b.Fatalf("xray: %d %v", len(x), e)
		}
	}
}
func TestInboundAccountsPerRender(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	if err = db.AutoMigrate(&model.Tls{}, &model.Inbound{}, &model.Client{}); err != nil {
		t.Fatal(err)
	}
	for idx, engine := range []string{model.CoreTypeSingBox, model.CoreTypeXray} {
		in := model.Inbound{Id: uint(idx + 1), CoreType: engine, Type: "mixed", Tag: engine, Options: json.RawMessage(`{"listen":"127.0.0.1","listen_port":15001}`)}
		if err := db.Create(&in).Error; err != nil {
			t.Fatal(err)
		}
	}
	user := model.Client{Name: "active", Enable: true, Inbounds: json.RawMessage(`[1,2,1,2]`), Config: json.RawMessage(`{"mixed":{"username":"m","password":"p"},"socks":{"username":"s","password":"q"}}`)}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	s := new(InboundService)
	sb, err := s.GetAllConfig(db)
	var got struct{ Users []struct{ Username string } }
	if err != nil || len(sb) != 1 || json.Unmarshal(sb[0], &got) != nil || len(got.Users) != 1 || got.Users[0].Username != "m" {
		t.Fatalf("sing-box credentials %v", err)
	}
	xr, err := s.GetAllXrayConfig(db)
	if err != nil || len(xr) != 1 {
		t.Fatalf("xray credentials %v", err)
	}
	accounts := xr[0]["settings"].(map[string]any)["accounts"].([]map[string]any)
	if len(accounts) != 1 || accounts[0]["user"] != "s" {
		t.Fatal("wrong Xray credential")
	}
	if err := db.Model(&user).Update("enable", false).Error; err != nil {
		t.Fatal(err)
	}
	names, err := inboundUserNames(db)
	if err != nil || len(names) != 2 || len(names[1]) != 1 || names[1][0] != "active" || len(names[2]) != 1 {
		t.Fatal("missing or repeated assigned user in overview")
	}
	if in, err := s.GetAllConfig(db); err != nil || len(in) != 0 {
		t.Fatalf("disabled account left a listener %v", err)
	}
	if in, err := s.GetAllXrayConfig(db); err != nil || len(in) != 0 {
		t.Fatalf("disabled account left an Xray listener %v", err)
	}
	if err := db.Model(&user).Updates(map[string]any{"enable": true, "config": json.RawMessage(`{"vless":{"name":"keep-xtls-rprx-vision","flow":"xtls-rprx-vision"}}`)}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetAllConfig(db); err == nil {
		t.Fatal("accepted missing mixed credentials")
	}
	if _, err := s.GetAllXrayConfig(db); err == nil {
		t.Fatal("accepted missing Xray credentials")
	}
	v, err := s.fetchUsers(db, "vless", 1, nil)
	var fields map[string]string
	if err != nil || len(v) != 1 || json.Unmarshal(v[0], &fields) != nil || fields["flow"] != "" || fields["name"] != "keep-xtls-rprx-vision" {
		t.Fatalf("Vision changed identity %v", err)
	}
}
