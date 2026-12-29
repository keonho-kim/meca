// Purpose: Verify TLS against the Windows chain engine without network retrieval.
// Pattern: Build-selected platform adapter.
// Usage: The shared dialer separately checks SANs including IP literals.
// Related: internal/tools/browser/webfetch/trust_native.go.
package webfetch

import (
	"crypto/x509"
	"unsafe"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"golang.org/x/sys/windows"
)

func offlineChain(host string, certs []*x509.Certificate) error {
	store, err := windows.CertOpenStore(windows.CERT_STORE_PROV_MEMORY, 0, 0, 0, 0)
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)
	var leaf *windows.CertContext
	for i, c := range certs {
		if len(c.Raw) == 0 {
			return fault.New(diag.PermissionDenied, diag.WebFetchTLSUntrusted)
		}
		handle, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING, &c.Raw[0], uint32(len(c.Raw)))
		if err != nil {
			return err
		}
		if i == 0 {
			leaf = handle
			defer windows.CertFreeCertificateContext(leaf)
			continue
		}
		err = windows.CertAddCertificateContextToStore(store, handle, windows.CERT_STORE_ADD_ALWAYS, nil)
		windows.CertFreeCertificateContext(handle)
		if err != nil {
			return err
		}
	}
	const (
		cacheOnly    = 0x00000004
		noRootUpdate = 0x00000100
		noAIA        = 0x00002000
	)
	var chain *windows.CertChainContext
	var para windows.CertChainPara
	para.Size = uint32(unsafe.Sizeof(para))
	oid, _ := windows.BytePtrFromString("1.3.6.1.5.5.7.3.1") // TLS server authentication
	para.RequestedUsage.Usage = windows.CertEnhKeyUsage{Length: 1, UsageIdentifiers: &oid}
	if err := windows.CertGetCertificateChain(0, leaf, nil, store, &para, cacheOnly|noRootUpdate|noAIA, 0, &chain); err != nil {
		return err
	}
	defer windows.CertFreeCertificateChain(chain)
	name, err := windows.UTF16PtrFromString(host)
	if err != nil {
		return err
	}
	ssl := windows.SSLExtraCertChainPolicyPara{AuthType: windows.AUTHTYPE_SERVER, ServerName: name}
	ssl.Size = uint32(unsafe.Sizeof(ssl))
	policy := windows.CertChainPolicyPara{ExtraPolicyPara: windows.Pointer(unsafe.Pointer(&ssl))}
	policy.Size = uint32(unsafe.Sizeof(policy))
	var status windows.CertChainPolicyStatus
	status.Size = uint32(unsafe.Sizeof(status))
	if err := windows.CertVerifyCertificateChainPolicy(windows.CERT_CHAIN_POLICY_SSL, chain, &policy, &status); err != nil {
		return err
	}
	if chain.TrustStatus.ErrorStatus != 0 || status.Error != 0 {
		return fault.New(diag.PermissionDenied, diag.WebFetchTLSUntrusted)
	}
	return nil
}
