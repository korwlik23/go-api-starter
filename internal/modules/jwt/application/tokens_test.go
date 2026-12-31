package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/jwt/domain"
	"github.com/stretchr/testify/require"
)

type stub struct {
	user    User
	granted []string
	signed  domain.Token
	bad     bool
	down    error
}

func (stub *stub) Current(context.Context, string) (User, error)     { return stub.user, stub.down }
func (stub *stub) Granted(context.Context, string) ([]string, error) { return stub.granted, nil }

func (stub *stub) Sign(token domain.Token) (string, error) {
	stub.signed = token
	return "raw", nil
}

func (stub *stub) Verify(string, time.Time) (domain.Token, error) {
	if stub.bad {
		return domain.Token{}, errors.New("bad signature")
	}
	return stub.signed, nil
}

var now = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

func newTestIssue(t *testing.T, stub *stub) *Issue {
	t.Helper()

	issue, err := NewIssue(IssueDependencies{
		Users: stub, Grants: stub, Signer: stub, Withheld: []string{"jwt.tokens.issue.own"},
		NewID: func() (string, error) { return "id", nil }, Now: func() time.Time { return now },
	})
	require.NoError(t, err)
	return issue
}

func newStub() *stub {
	return &stub{user: User{Active: true, AuthorizationVersion: 3}, granted: []string{"b.b.read.own", "a.a.read.own", "jwt.tokens.issue.own"}}
}

func TestATokenListsWhatItMayDoAndNeverRenewsItself(t *testing.T) {
	stub := newStub()
	issued, err := newTestIssue(t, stub).Execute(t.Context(), IssueCommand{UserID: "u"})
	require.NoError(t, err)
	require.Equal(t, "raw", issued.Raw)
	require.Equal(t, domain.Token{
		ID: "id", UserID: "u", AuthorizationVersion: 3, Scopes: []string{"a.a.read.own", "b.b.read.own"},
		IssuedAt: now, ExpiresAt: now.Add(15 * time.Minute),
	}, stub.signed)
}

func TestATokenIsNeverWiderThanItsCaller(t *testing.T) {
	for name, test := range map[string]struct {
		command IssueCommand
		want    []string
	}{
		"narrowed by request": {IssueCommand{UserID: "u", Requested: []string{"a.a.read.own", "a.a.read.own"}}, []string{"a.a.read.own"}},
		"limited by the key":  {IssueCommand{UserID: "u", Limited: true, Limit: []string{"b.b.read.own", "z.z.read.own", "jwt.tokens.issue.own"}}, []string{"b.b.read.own"}},
		"beyond the key":      {IssueCommand{UserID: "u", Limited: true, Limit: []string{"b.b.read.own"}, Requested: []string{"a.a.read.own"}}, nil},
		"not granted":         {IssueCommand{UserID: "u", Requested: []string{"z.z.read.own"}}, nil},
		"asks to renew":       {IssueCommand{UserID: "u", Requested: []string{"jwt.tokens.issue.own"}}, nil},
		"nothing left":        {IssueCommand{UserID: "u", Limited: true}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			issued, err := newTestIssue(t, newStub()).Execute(t.Context(), test.command)
			if test.want == nil {
				require.ErrorIs(t, err, ErrScopeNotGranted)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, issued.Token.Scopes)
		})
	}
	off := newStub()
	off.user.Active = false
	_, err := newTestIssue(t, off).Execute(t.Context(), IssueCommand{UserID: "u"})
	require.ErrorIs(t, err, ErrUnauthenticated)
}

func TestATokenEndsWithTheStateOfItsUser(t *testing.T) {
	stub := newStub()
	stub.signed = domain.Token{UserID: "u", AuthorizationVersion: 3}
	authenticate, err := NewAuthenticate(stub, stub, func() time.Time { return now })
	require.NoError(t, err)
	_, err = authenticate.Execute(t.Context(), "raw")
	require.NoError(t, err)

	stub.user.AuthorizationVersion = 4
	_, err = authenticate.Execute(t.Context(), "raw")
	require.ErrorIs(t, err, ErrUnauthenticated)
	stub.user = User{AuthorizationVersion: 3}
	_, err = authenticate.Execute(t.Context(), "raw")
	require.ErrorIs(t, err, ErrUnauthenticated)
	stub.bad = true
	_, err = authenticate.Execute(t.Context(), "raw")
	require.ErrorIs(t, err, ErrUnauthenticated)
	stub.bad, stub.down = false, errors.New("database down")
	_, err = authenticate.Execute(t.Context(), "raw")
	require.ErrorContains(t, err, "database down")
}
