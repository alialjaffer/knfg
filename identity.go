package main

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
)

type identity struct {
	Who  string
	Role string
}

// The cert subject is the only role information a kubeconfig carries without
// asking the cluster, so ls stays offline and instant.
func identOf(k *kubeconfig, ctxName string) identity {
	if k == nil {
		return identity{}
	}
	user := field(k.body("contexts", ctxName), "user")
	body := k.body("users", user)
	if body == nil {
		return identity{}
	}

	if data := field(body, "client-certificate-data"); data != "" {
		if id, ok := identFromCert(data); ok {
			return id
		}
		return identity{Role: "cert"}
	}
	if path := field(body, "client-certificate"); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			if id, ok := identFromPEM(b); ok {
				return id
			}
		}
		return identity{Role: "cert-file"}
	}
	if exec := mappingValue(body, "exec"); exec != nil {
		return identity{Role: "exec:" + filepath.Base(field(exec, "command"))}
	}
	if provider := mappingValue(body, "auth-provider"); provider != nil {
		return identity{Role: "auth-provider:" + field(provider, "name")}
	}
	if field(body, "token") != "" || field(body, "tokenFile") != "" {
		return identity{Role: "token"}
	}
	if field(body, "username") != "" {
		return identity{Role: "basic"}
	}
	return identity{}
}

func identFromCert(b64 string) (identity, bool) {
	der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return identity{}, false
	}
	return identFromPEM(der)
}

func identFromPEM(b []byte) (identity, bool) {
	block, _ := pem.Decode(b)
	if block == nil {
		return identity{}, false
	}
	if block == nil {
		return identity{}, false
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return identity{}, false
	}

	id := identity{Who: cert.Subject.CommonName}
	var groups []string
	for _, g := range cert.Subject.Organization {
		if g == "system:masters" {
			return identity{Who: id.Who, Role: "admin"}, true
		}
		// Kubernetes group names never contain spaces; a spaced organization is
		// the company name a self-signed template filled in.
		if strings.TrimSpace(g) != "" && !strings.ContainsAny(g, " \t") {
			groups = append(groups, g)
		}
	}
	if len(groups) > 0 {
		id.Role = strings.Join(groups, ",")
		return id, true
	}
	if id.Who != "" {
		id.Role = "user"
	}
	return id, true
}
