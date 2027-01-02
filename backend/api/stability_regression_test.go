package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/gin-gonic/gin"
)

func TestGetRemoteIpTrustsOnlyLocalOrPrivateProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)

	makeCtx := func(remoteAddr, xff string) *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remoteAddr
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		c.Request = req
		return c
	}

	if got := getRemoteIp(makeCtx("127.0.0.1:45678", " 203.0.113.9 , 10.0.0.1 ")); got != "203.0.113.9" {
		t.Fatalf("loopback proxy XFF ignored or untrimmed: got %q", got)
	}
	if got := getRemoteIp(makeCtx("198.51.100.20:54321", "1.2.3.4")); got != "198.51.100.20" {
		t.Fatalf("public peer spoofed XFF was trusted: got %q", got)
	}
	if got := getRemoteIp(makeCtx("127.0.0.1:45678", "not-an-ip")); got != "127.0.0.1" {
		t.Fatalf("malformed XFF should fall back to peer IP: got %q", got)
	}
}

func TestUserChangePassAndAddTokenRejectInvalidState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "user-guard.db")); err != nil {
		t.Fatal(err)
	}
	hashed, err := util.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	u := model.User{Username: "admin", Password: hashed}
	if err := database.GetDB().Create(&u).Error; err != nil {
		t.Fatal(err)
	}

	us := &service.UserService{}
	if err := us.ChangePass("1", "secret123", "   ", "newpass123"); err == nil {
		t.Fatal("ChangePass accepted empty username")
	}
	if err := us.ChangePass("1", "secret123", "admin2", ""); err == nil {
		t.Fatal("ChangePass accepted empty password")
	}
	if _, err := us.AddToken("missing-user", 7, "orphan"); err == nil {
		t.Fatal("AddToken created token for missing user (userId=0)")
	}
}
