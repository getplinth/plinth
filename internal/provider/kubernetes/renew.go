package kubernetes

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	authnv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/getplinth/plinth/internal/provider"
)

var _ provider.Renewer = (*Driver)(nil)

type tokenClaims struct {
	Subject  string `json:"sub"`
	IssuedAt int64  `json:"iat"`
	Expires  int64  `json:"exp"`
}

// claims reads a ServiceAccount token without verifying it: the cluster does
// that. ok is false for tokens that carry no expiry, which are never renewed.
func claims(token string) (c tokenClaims, namespace, name string, ok bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return c, "", "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(raw, &c) != nil || c.IssuedAt <= 0 || c.Expires <= c.IssuedAt {
		return c, "", "", false
	}
	sub := strings.Split(c.Subject, ":")
	if len(sub) != 4 || sub[0] != "system" || sub[1] != "serviceaccount" {
		return c, "", "", false
	}
	return c, sub[2], sub[3], true
}

// Renew asks the cluster for a new token once less than half of the current
// one's lifetime is left. The new token has the same lifetime, unless the
// cluster allows less.
func (d *Driver) Renew(ctx context.Context) (map[string]string, error) {
	c, namespace, name, ok := claims(d.cfg["token"])
	if !ok {
		return nil, nil
	}
	lifetime := c.Expires - c.IssuedAt
	if c.Expires-d.now().Unix() > lifetime/2 {
		return nil, nil
	}
	res, err := d.cs.CoreV1().ServiceAccounts(namespace).CreateToken(ctx, name,
		&authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &lifetime}}, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("kubernetes: renew token (expires %s): %w", time.Unix(c.Expires, 0).UTC().Format(time.RFC3339), err)
	}
	if res.Status.Token == "" {
		return nil, fmt.Errorf("kubernetes: renew token: the cluster returned none")
	}
	cfg := maps.Clone(d.cfg)
	cfg["token"] = res.Status.Token
	return cfg, nil
}
