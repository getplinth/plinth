package kubernetes

import (
	"context"
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	authnv1 "k8s.io/api/authentication/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func testToken(sub string, issued, expires time.Time) string {
	payload := fmt.Sprintf(`{"sub":%q,"iat":%d,"exp":%d}`, sub, issued.Unix(), expires.Unix())
	return "header." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".signature"
}

func TestRenew(t *testing.T) {
	now := time.Now()
	const sa = "system:serviceaccount:plinth-system:plinth"
	cases := map[string]struct {
		token string
		want  bool
	}{
		"fresh":                {testToken(sa, now.Add(-time.Hour), now.Add(23*time.Hour)), false},
		"past half":            {testToken(sa, now.Add(-13*time.Hour), now.Add(11*time.Hour)), true},
		"not a token":          {"opaque", false},
		"no expiry":            {testToken(sa, now, time.Unix(0, 0)), false},
		"not a ServiceAccount": {testToken("alice", now.Add(-13*time.Hour), now.Add(11*time.Hour)), false},
	}
	for name, c := range cases {
		cs := fake.NewClientset()
		asked := int64(0)
		cs.PrependReactor("create", "serviceaccounts", func(a k8stesting.Action) (bool, runtime.Object, error) {
			req := a.(k8stesting.CreateAction).GetObject().(*authnv1.TokenRequest)
			if a.GetSubresource() != "token" || a.GetNamespace() != "plinth-system" {
				t.Errorf("unexpected action %v", a)
			}
			asked = *req.Spec.ExpirationSeconds
			return true, &authnv1.TokenRequest{Status: authnv1.TokenRequestStatus{Token: "new-token"}}, nil
		})
		d := New(cs, false)
		d.cfg = map[string]string{"server": "https://k8s.example.com", "token": c.token}
		cfg, err := d.Renew(context.Background())
		if err != nil || (cfg != nil) != c.want {
			t.Errorf("%s: got (%v, %v), want renewal %v", name, cfg != nil, err, c.want)
			continue
		}
		if c.want && (cfg["token"] != "new-token" || cfg["server"] != "https://k8s.example.com" || asked != 86400 || d.cfg["token"] != c.token) {
			t.Errorf("%s: cfg %v, asked %ds", name, cfg, asked)
		}
	}
}
