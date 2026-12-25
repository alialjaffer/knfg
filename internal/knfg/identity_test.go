package knfg

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func certPEM(t *testing.T, org, cn string) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	subject := pkix.Name{CommonName: cn}
	if org != "" {
		subject.Organization = []string{org}
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      subject,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func configWithCert(t *testing.T, org, cn string) *kubeconfig {
	t.Helper()
	b64 := base64.StdEncoding.EncodeToString(certPEM(t, org, cn))
	return mustParse(t, `apiVersion: v1
kind: Config
clusters:
- name: c
  cluster: {server: https://c:6443}
contexts:
- name: ctx
  context: {cluster: c, user: u}
current-context: ctx
users:
- name: u
  user: {client-certificate-data: `+b64+`}
`)
}

func TestRoleFromCert(t *testing.T) {
	t.Parallel()
	id := identOf(configWithCert(t, "system:masters", "masterclient"), "ctx")
	if id.Role != "admin" || id.Who != "masterclient" {
		t.Fatalf("%+v", id)
	}
}

func TestRoleFromCertGroup(t *testing.T) {
	t.Parallel()
	id := identOf(configWithCert(t, "developers", "alice"), "ctx")
	if id.Role != "developers" || id.Who != "alice" {
		t.Fatalf("%+v", id)
	}
}

func TestRoleFromCertWithoutGroups(t *testing.T) {
	t.Parallel()
	id := identOf(configWithCert(t, "", "bob"), "ctx")
	if id.Role != "user" || id.Who != "bob" {
		t.Fatalf("%+v", id)
	}
}

func TestRoleFromExec(t *testing.T) {
	t.Parallel()
	k := mustParse(t, `apiVersion: v1
kind: Config
contexts:
- name: ctx
  context: {cluster: c, user: u}
users:
- name: u
  user:
    exec:
      command: /usr/local/bin/kubelogin
      args: [get-token]
`)
	if id := identOf(k, "ctx"); id.Role != "exec:kubelogin" {
		t.Fatalf("%+v", id)
	}
}

func TestCurrentLong(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	seed(t, root, store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}})
	if _, err := run(t, root, "pair:a"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, root, "current", "--long")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "pair:a\texec:aws" {
		t.Fatalf("got %q", out)
	}
	if plain, _ := run(t, root, "current"); plain != "pair:a\n" {
		t.Fatalf("plain current changed: %q", plain)
	}
}

func TestRoleFromCertFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "client.crt")
	if err := os.WriteFile(path, certPEM(t, "system:masters", "filed"), 0o600); err != nil {
		t.Fatal(err)
	}
	k := mustParse(t, `apiVersion: v1
kind: Config
clusters:
- name: c
  cluster: {server: https://c:6443}
contexts:
- name: ctx
  context: {cluster: c, user: u}
current-context: ctx
users:
- name: u
  user: {client-certificate: `+path+`}
`)
	if id := identOf(k, "ctx"); id.Role != "admin" || id.Who != "filed" {
		t.Fatalf("%+v", id)
	}
}

func TestCompanyOrgIsNotARole(t *testing.T) {
	t.Parallel()
	id := identOf(configWithCert(t, "Internet Widgits Pty Ltd", "jim"), "ctx")
	if id.Role != "user" || id.Who != "jim" {
		t.Fatalf("%+v", id)
	}
}
