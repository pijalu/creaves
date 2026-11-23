package actions

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"creaves/models"

	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newAuthTestClient(t *testing.T, baseURL, locale string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	parsed, err := url.Parse(baseURL)
	require.NoError(t, err)
	client.Jar.SetCookies(parsed, []*http.Cookie{{Name: "lang", Value: locale}})
	return client
}

func postAuthAttempt(t *testing.T, client *http.Client, baseURL, login, password string) (int, string, http.Header) {
	t.Helper()
	resp, err := client.Get(baseURL + "/auth/new")
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	token := csrfTokenRe.FindSubmatch(body)
	require.NotNil(t, token, "no authenticity_token on /auth/new")

	values := url.Values{
		"Login":              {login},
		"Password":           {password},
		"authenticity_token": {string(token[1])},
	}
	resp, err = client.PostForm(baseURL+"/auth/", values)
	require.NoError(t, err)
	body, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	return resp.StatusCode, string(body), resp.Header
}

func requireAnonymous(t *testing.T, client *http.Client, baseURL string) {
	t.Helper()
	resp, err := client.Get(baseURL + "/")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusFound, resp.StatusCode)
	require.Equal(t, "/auth/new", resp.Header.Get("Location"))
}

func TestAuthCreateCredentialErrors(t *testing.T) {
	requireMySQLTestDB(t)
	approvedLogin, _ := testUserFixture(t, false)

	unapprovedLogin := "tuauth_" + uuid.Must(uuid.NewV4()).String()[:8]
	unapprovedPassword := "NotApprovedPass123"
	unapproved := &models.User{
		Login: unapprovedLogin, Approved: false,
		Password: unapprovedPassword, PasswordConfirmation: unapprovedPassword,
	}
	_, err := unapproved.Create(models.DB)
	require.NoError(t, err)
	t.Cleanup(func() {
		models.DB.RawQuery("DELETE FROM users WHERE login = ?", unapprovedLogin).Exec()
	})

	srv := httptest.NewServer(App())
	t.Cleanup(srv.Close)

	t.Run("unknown login renders the same localized form error", func(t *testing.T) {
		unknownLogin := "missing_" + uuid.Must(uuid.NewV4()).String()
		client := newAuthTestClient(t, srv.URL, "en-US")
		status, body, _ := postAuthAttempt(t, client, srv.URL, unknownLogin, "wrong-password")
		require.Equal(t, http.StatusUnauthorized, status, body)
		assert.Contains(t, body, "Invalid login/password")
		assert.Contains(t, body, `value="`+unknownLogin+`"`, "entered login should be retained")
		assert.NotContains(t, body, "mysql select one")
		requireAnonymous(t, client, srv.URL)
	})

	t.Run("wrong password remains generic", func(t *testing.T) {
		client := newAuthTestClient(t, srv.URL, "en-US")
		status, body, _ := postAuthAttempt(t, client, srv.URL, approvedLogin, "definitely-wrong")
		require.Equal(t, http.StatusUnauthorized, status, body)
		assert.Contains(t, body, "Invalid login/password")
		assert.NotContains(t, body, "Account not approved yet")
		requireAnonymous(t, client, srv.URL)
	})

	t.Run("unapproved account keeps its specific error", func(t *testing.T) {
		client := newAuthTestClient(t, srv.URL, "en-US")
		status, body, _ := postAuthAttempt(t, client, srv.URL, unapprovedLogin, unapprovedPassword)
		require.Equal(t, http.StatusUnauthorized, status, body)
		assert.Contains(t, body, "Account not approved yet")
		requireAnonymous(t, client, srv.URL)
	})
}

func TestAuthCreateValidLogin(t *testing.T) {
	requireMySQLTestDB(t)
	login, password := testUserFixture(t, false)
	srv := httptest.NewServer(App())
	t.Cleanup(srv.Close)
	client := newAuthTestClient(t, srv.URL, "en-US")

	status, _, header := postAuthAttempt(t, client, srv.URL, strings.ToUpper(login), password)
	require.Equal(t, http.StatusFound, status)
	require.Equal(t, "/", header.Get("Location"))

	resp, err := client.Get(srv.URL + "/")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}
