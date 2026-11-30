package line

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const membershipSubject = "U0123456789abcdef0123456789abcdef"

type membershipTransport func(*http.Request) (*http.Response, error)

func (f membershipTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMembershipRequiresMatchingCurrentProfile(t *testing.T) {
	group := "C" + strings.Repeat("a", 32)
	for _, tc := range []struct {
		name, body string
		status     int
		member     bool
		failed     bool
	}{
		{"matching profile", `{"userId":"` + membershipSubject + `"}`, 200, true, false},
		{"bad request is unavailable", ``, 400, false, true},
		{"server failure", ``, 500, false, true},
		{"not a member", ``, 404, false, false},
		{"rate limited", `{}`, 429, false, true},
		{"forbidden", `{}`, 403, false, true},
		{"mismatched profile", `{"userId":"another"}`, 200, false, true},
		{"missing profile", `{}`, 200, false, true},
		{"invalid JSON", `{`, 200, false, true},
		{"oversized profile", `{"padding":"` + strings.Repeat("x", 32768) + `","userId":"` + membershipSubject + `"}`, 200, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: membershipTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodGet || r.URL.Host != "api.line.me" || r.URL.EscapedPath() != "/v2/bot/group/"+group+"/member/"+membershipSubject || r.Header.Get("Authorization") != "Bearer credential" {
					t.Fatalf("unexpected membership request: %s %s", r.Method, r.URL)
				}
				deadline, ok := r.Context().Deadline()
				if !ok || time.Until(deadline) > time.Second {
					t.Fatal("membership request must remain bounded")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}
			membership := Membership{Token: "credential", Client: client}
			got, err := membership.IsMember(context.Background(), group, membershipSubject)
			if got != tc.member || errors.Is(err, ErrMembershipUnavailable) != tc.failed || calls != 1 {
				t.Fatalf("member=%v err=%v calls=%d", got, err, calls)
			}
		})
	}
}

func TestMembershipFailsClosedBeforeSendingInvalidInput(t *testing.T) {
	client := &http.Client{Transport: membershipTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input must not send a membership request")
		return nil, errors.New("unexpected request")
	})}
	group := "C" + strings.Repeat("a", 32)
	for _, tc := range []struct {
		membership  *Membership
		group, user string
	}{
		{nil, group, membershipSubject},
		{&Membership{Token: "credential"}, group, membershipSubject},
		{&Membership{Client: client}, group, membershipSubject},
		{&Membership{Token: "credential", Client: client}, "bad-group", membershipSubject},
		{&Membership{Token: "credential", Client: client}, group, ""},
		{&Membership{Token: "credential", Client: client}, group, "18c31097-d989-48b8-a066-ea2bac9c5bf1"},
	} {
		if got, err := tc.membership.IsMember(context.Background(), tc.group, tc.user); got || !errors.Is(err, ErrMembershipUnavailable) {
			t.Fatalf("invalid request allowed: member=%v err=%v", got, err)
		}
	}
}

func TestMembershipCancellationAndRedirectStayUnavailable(t *testing.T) {
	group := "C" + strings.Repeat("a", 32)
	t.Run("cancelled request", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		client := &http.Client{Transport: membershipTransport(func(r *http.Request) (*http.Response, error) {
			return nil, r.Context().Err()
		})}
		membership := Membership{Token: "credential", Client: client}
		if member, err := membership.IsMember(ctx, group, membershipSubject); member || !errors.Is(err, ErrMembershipUnavailable) {
			t.Fatalf("cancelled membership allowed: %v %v", member, err)
		}
	})
	t.Run("redirect rejected by configured client", func(t *testing.T) {
		calls := 0
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: membershipTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://another.example/profile"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		})}
		membership := Membership{Token: "credential", Client: client}
		if member, err := membership.IsMember(context.Background(), group, membershipSubject); member || !errors.Is(err, ErrMembershipUnavailable) || calls != 1 {
			t.Fatalf("redirect membership allowed or followed: %v %v calls=%d", member, err, calls)
		}
	})
}

// A caller's deadline must win over the attendance-specific lookup budget.
func TestMembershipLookupBudgets(t *testing.T) {
	group := "C" + strings.Repeat("a", 32)
	for _, budget := range []time.Duration{time.Second, 5 * time.Second} {
		t.Run(budget.String(), func(t *testing.T) {
			client := &http.Client{Transport: membershipTransport(func(r *http.Request) (*http.Response, error) {
				deadline, ok := r.Context().Deadline()
				if !ok || time.Until(deadline) > budget || time.Until(deadline) < budget-time.Second/2 {
					t.Fatal("lookup did not preserve its configured budget")
				}
				return nil, errors.New("network unavailable")
			})}
			m := &Membership{Token: "credential", Client: client, Timeout: budget}
			if member, err := m.IsMember(context.Background(), group, membershipSubject); member || !errors.Is(err, ErrMembershipUnavailable) {
				t.Fatalf("network failure authorized: %v %v", member, err)
			}
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	client := &http.Client{Transport: membershipTransport(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	m := &Membership{Token: "credential", Client: client, Timeout: 5 * time.Second}
	if member, err := m.IsMember(ctx, group, membershipSubject); member || !errors.Is(err, ErrMembershipUnavailable) {
		t.Fatalf("timeout authorized: %v %v", member, err)
	}
}
