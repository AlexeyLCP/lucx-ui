package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/crypto"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
)

// TestUpdateUserRefreshesSessionEpoch verifies that changing username/password
// refreshes the caller's session cookie with the incremented LoginEpoch so the
// admin is not immediately logged out on the very next request.
func TestUpdateUserRefreshesSessionEpoch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbDir := t.TempDir()
	t.Setenv("XUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "x-ui.db"))

	const (
		oldUser = "admin-before"
		oldPass = "OldPass#12345"
		newUser = "admin-after"
		newPass = "NewPass#67890"
	)
	hashed, err := crypto.HashPasswordAsBcrypt(oldPass)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	var first model.User
	if err := database.GetDB().First(&first).Error; err != nil {
		t.Fatalf("load first user: %v", err)
	}
	if err := database.GetDB().Model(&first).Updates(map[string]any{
		"username":    oldUser,
		"password":    hashed,
		"login_epoch": int64(3),
	}).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}

	engine := gin.New()
	store := cookie.NewStore([]byte("update-user-epoch-test-secret"))
	engine.Use(sessions.Sessions("3x-ui", store))
	engine.GET("/test-login", func(c *gin.Context) {
		var u model.User
		if err := database.GetDB().First(&u, first.Id).Error; err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		if err := session.SetLoginUser(c, &u); err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusOK)
	})
	engine.GET("/test-whoami", func(c *gin.Context) {
		u := session.GetLoginUser(c)
		if u == nil {
			c.Status(http.StatusUnauthorized)
			return
		}
		c.String(http.StatusOK, "%s:%d", u.Username, u.LoginEpoch)
	})
	NewSettingController(engine.Group("/panel/api"))

	// 1. Establish authenticated session cookie at epoch 3.
	loginRec := httptest.NewRecorder()
	engine.ServeHTTP(loginRec, httptest.NewRequest(http.MethodGet, "/test-login", nil))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200", loginRec.Code)
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after login")
	}

	// 2. Call updateUser with the active session cookie.
	form := url.Values{
		"oldUsername": {oldUser},
		"oldPassword": {oldPass},
		"newUsername": {newUser},
		"newPassword": {newPass},
	}
	updReq := httptest.NewRequest(http.MethodPost, "/panel/api/setting/updateUser", strings.NewReader(form.Encode()))
	updReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, ck := range cookies {
		updReq.AddCookie(ck)
	}
	updRec := httptest.NewRecorder()
	engine.ServeHTTP(updRec, updReq)
	if updRec.Code != http.StatusOK || !strings.Contains(updRec.Body.String(), `"success":true`) {
		t.Fatalf("updateUser failed: code=%d body=%s", updRec.Code, updRec.Body.String())
	}

	// 3. Verify the DB incremented login_epoch.
	var after model.User
	if err := database.GetDB().First(&after, first.Id).Error; err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if after.LoginEpoch <= 3 {
		t.Fatalf("DB login_epoch = %d, want > 3", after.LoginEpoch)
	}

	// 4. Subsequent request with the refreshed Set-Cookie must stay authenticated.
	refreshedCookies := updRec.Result().Cookies()
	if len(refreshedCookies) == 0 {
		t.Fatal("expected refreshed session cookie from updateUser")
	}
	meReq := httptest.NewRequest(http.MethodGet, "/test-whoami", nil)
	for _, ck := range refreshedCookies {
		meReq.AddCookie(ck)
	}
	meRec := httptest.NewRecorder()
	engine.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("subsequent request with refreshed cookie got %d, want 200 (admin was logged out)", meRec.Code)
	}
	if !strings.HasPrefix(meRec.Body.String(), newUser+":") {
		t.Fatalf("whoami body = %q, want prefix %q", meRec.Body.String(), newUser+":")
	}

	// 5. Old cookie from before password change must be rejected (stale epoch).
	staleReq := httptest.NewRequest(http.MethodGet, "/test-whoami", nil)
	for _, ck := range cookies {
		staleReq.AddCookie(ck)
	}
	staleRec := httptest.NewRecorder()
	engine.ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusUnauthorized {
		t.Fatalf("old session cookie returned %d, want 401", staleRec.Code)
	}
}
