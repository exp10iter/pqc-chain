package main

import (
	"bytes"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/subtle"
	"crypto/x509"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"pqc-chain/pos"
	"strings"
	"time"
)

// The web console is deliberately bound to loopback. Do not expose this
// development control plane directly to the Internet.
//
//go:embed web/index.html
var webAssets embed.FS

const webListenAddr = "127.0.0.1:8787"

type webAPI struct {
	token       string
	posRegistry *pos.Registry
}

type webStatus struct {
	OK                   bool   `json:"ok"`
	Blocks               int    `json:"blocks"`
	LastIndex            uint64 `json:"last_index"`
	LastHash             string `json:"last_hash"`
	IntegrityValid       bool   `json:"integrity_valid"`
	AuthorizationPresent bool   `json:"authorization_present"`
	AuthorizationValid   bool   `json:"authorization_valid"`
	ValidatorID          string `json:"validator_id,omitempty"`
	AuthorizedFromBlock  int    `json:"authorized_from_block,omitempty"`
	Algorithm            string `json:"algorithm"`
	Mode                 string `json:"mode"`
	Message              string `json:"message,omitempty"`
}

type webCertificate struct {
	Type               string `json:"type"`
	Version            int    `json:"version"`
	CertificateSHA256  string `json:"certificate_sha256"`
	IssuerSHA256       string `json:"issuer_sha256"`
	RootSHA256         string `json:"root_sha256"`
	SignatureAlgorithm string `json:"signature_algorithm"`
	Block              uint64 `json:"block"`
}

type webAuditEvent struct {
	Block     uint64 `json:"block"`
	Timestamp int64  `json:"timestamp"`
	Type      string `json:"type"`
	Summary   string `json:"summary"`
	Hash      string `json:"hash"`
}

func startWebServer() error {
	if _, err := os.Stat(chainFile); err != nil {
		return fmt.Errorf("cannot start web console: %s: %w", chainFile, err)
	}
	if _, err := net.ResolveTCPAddr("tcp", webListenAddr); err != nil {
		return err
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return err
	}
	token := hex.EncodeToString(tokenBytes)
	// Save the local API token with owner-only permissions for reuse.
	if err := os.WriteFile(".web-token", []byte(token+"\n"), 0600); err != nil {
		return fmt.Errorf("write .web-token: %w", err)
	}

	registry, err := loadWebPOSRegistry()
	if err != nil {
		return err
	}
	api := &webAPI{token: token, posRegistry: registry}
	mux := http.NewServeMux()
	mux.HandleFunc("/", api.serveIndex)
	mux.HandleFunc("/api/status", api.protect(api.status))
	mux.HandleFunc("/api/chain", api.protect(api.chain))
	mux.HandleFunc("/api/verify", api.protect(api.verify))
	mux.HandleFunc("/api/blocks", api.protect(api.addBlock))
	mux.HandleFunc("/api/validator/authorize", api.protect(api.authorize))
	mux.HandleFunc("/api/certificates", api.protect(api.certificates))
	mux.HandleFunc("/api/certificates/register", api.protect(api.registerCert))
	mux.HandleFunc("/api/audit", api.protect(api.audit))
	mux.HandleFunc("/api/pos/status", api.protect(api.posStatus))
	mux.HandleFunc("/api/pos/validators", api.protect(api.posValidators))
	mux.HandleFunc("/api/pos/validator", api.protect(api.posValidator))
	mux.HandleFunc("/api/wallet/status", api.protect(api.walletStatus))
	mux.HandleFunc("/api/wallet/create", api.protect(api.walletCreate))
	mux.HandleFunc("/api/wallet/address", api.protect(api.walletAddress))
	mux.HandleFunc("/api/wallet/sign", api.protect(api.walletSign))
	mux.HandleFunc("/api/wallet/verify", api.protect(api.walletVerify))

	server := &http.Server{
		Addr:              webListenAddr,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	fmt.Println("PQC WEB CONSOLE")
	fmt.Println("URL: http://127.0.0.1:8787")
	fmt.Println("API token:", token)
	fmt.Println("Token file: .web-token (permissions 0600)")
	fmt.Println("Binding: loopback only; not reachable from other devices or the public Internet")
	log.Println("PQC web console listening on", webListenAddr)
	return server.ListenAndServe()
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (a *webAPI) protect(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" && origin != "http://127.0.0.1:8787" && origin != "http://localhost:8787" {
				webError(w, http.StatusForbidden, "origin rejected")
				return
			}
		}
		header := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if header == "" || len(header) != len(a.token) || subtle.ConstantTimeCompare([]byte(header), []byte(a.token)) != 1 {
			webError(w, http.StatusUnauthorized, "missing or invalid API token")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			webError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		next(w, r)
	}
}

func (a *webAPI) serveIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	data, err := webAssets.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "web UI unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func webJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func webError(w http.ResponseWriter, status int, message string) {
	webJSON(w, status, map[string]any{"ok": false, "error": message})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func inspectWebChain() (webStatus, []Block, error) {
	chain, err := readChain()
	if err != nil {
		return webStatus{}, nil, err
	}
	if len(chain) == 0 {
		return webStatus{}, nil, fmt.Errorf("empty chain")
	}
	for i, b := range chain {
		if b.Index != uint64(i) {
			return webStatus{}, nil, fmt.Errorf("invalid block index %d", i)
		}
		if err := verifyBlock(b); err != nil {
			return webStatus{}, nil, fmt.Errorf("block %d: %w", i, err)
		}
		if i > 0 && b.PrevHash != chain[i-1].Hash {
			return webStatus{}, nil, fmt.Errorf("broken chain at block %d", i)
		}
	}
	last := chain[len(chain)-1]
	st := webStatus{OK: true, Blocks: len(chain), LastIndex: last.Index, LastHash: last.Hash, IntegrityValid: true, Algorithm: "ML-DSA-65", Mode: "legacy-only"}

	authEventPresent := false
	for _, b := range chain {
		var marker struct {
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(b.Data), &marker) == nil && marker.Type == validatorEventType {
			authEventPresent = true
			break
		}
	}
	if !authEventPresent {
		st.Message = "Historical chain integrity is valid; no validator authorization event is recorded."
		return st, chain, nil
	}

	cert, authIndex, err := validatorAuthorizationFromChain(chain)
	if err != nil {
		return webStatus{}, nil, fmt.Errorf("validator authorization event is invalid: %w", err)
	}
	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return webStatus{}, nil, err
	}
	for i := authIndex; i < len(chain); i++ {
		decodedPub, err := mustMLDSAPublicKey(chain[i].PublicKey)
		if err != nil {
			return webStatus{}, nil, fmt.Errorf("block %d public key: %w", i, err)
		}
		pub, err := x509.MarshalPKIXPublicKey(decodedPub)
		if err != nil {
			return webStatus{}, nil, fmt.Errorf("block %d public key: %w", i, err)
		}
		if !bytes.Equal(pub, certPub) {
			return webStatus{}, nil, fmt.Errorf("block %d signer is not the authorized validator", i)
		}
	}
	st.AuthorizationPresent = true
	st.AuthorizationValid = true
	st.ValidatorID = "validator-001"
	st.AuthorizedFromBlock = authIndex
	st.Mode = "single-authorized-validator"
	st.Message = "Chain integrity and validator authorization are valid."
	return st, chain, nil
}

// Keep ML-DSA public-key decoding in one place. This uses the same standard
// library API as the CLI's verifyBlock implementation.
func mustMLDSAPublicKey(raw []byte) (*mldsa.PublicKey, error) {
	return mldsa.NewPublicKey(mldsa.MLDSA65(), raw)
}

func (a *webAPI) status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		webError(w, 405, "method not allowed")
		return
	}
	st, _, err := inspectWebChain()
	if err != nil {
		webError(w, 409, err.Error())
		return
	}
	webJSON(w, 200, st)
}

func (a *webAPI) chain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		webError(w, 405, "method not allowed")
		return
	}
	st, chain, err := inspectWebChain()
	if err != nil {
		webError(w, 409, err.Error())
		return
	}
	type row struct {
		Index          uint64 `json:"index"`
		Timestamp      int64  `json:"timestamp"`
		Data           string `json:"data"`
		Hash           string `json:"hash"`
		PrevHash       string `json:"prev_hash"`
		SignatureValid bool   `json:"signature_valid"`
		Authorized     bool   `json:"authorized"`
	}
	rows := make([]row, 0, len(chain))
	for _, b := range chain {
		rows = append(rows, row{Index: b.Index, Timestamp: b.Timestamp, Data: b.Data, Hash: b.Hash, PrevHash: b.PrevHash, SignatureValid: true, Authorized: st.AuthorizationValid && b.Index >= uint64(st.AuthorizedFromBlock)})
	}
	webJSON(w, 200, map[string]any{"status": st, "blocks": rows})
}

func (a *webAPI) verify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webError(w, 405, "method not allowed")
		return
	}
	st, _, err := inspectWebChain()
	if err != nil {
		webError(w, 409, err.Error())
		return
	}
	webJSON(w, 200, st)
}

func (a *webAPI) addBlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webError(w, 405, "method not allowed")
		return
	}
	var req struct {
		Data string `json:"data"`
	}
	if err := readJSON(w, r, &req); err != nil {
		webError(w, 400, "invalid JSON: "+err.Error())
		return
	}
	req.Data = strings.TrimSpace(req.Data)
	if req.Data == "" || len(req.Data) > 4096 {
		webError(w, 400, "data must contain 1..4096 bytes")
		return
	}
	if err := requireAuthorizedValidator(); err != nil {
		webError(w, 403, "block rejected: "+err.Error())
		return
	}
	if err := addBlock(req.Data); err != nil {
		webError(w, 500, err.Error())
		return
	}
	st, chain, err := inspectWebChain()
	if err != nil {
		webError(w, 500, "block was written but post-write verification failed: "+err.Error())
		return
	}
	webJSON(w, 201, map[string]any{"ok": true, "status": st, "block": chain[len(chain)-1]})
}

func ensureConfiguredRoot(uploadedPath string) error {
	configured, err := readCertificate("root-cert.pem")
	if err != nil {
		return fmt.Errorf("load configured root-cert.pem: %w", err)
	}
	uploaded, err := readCertificate(uploadedPath)
	if err != nil {
		return err
	}
	if !bytes.Equal(configured.Raw, uploaded.Raw) {
		return fmt.Errorf("uploaded Root CA does not match the node's configured root-cert.pem")
	}
	return nil
}

func (a *webAPI) authorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webError(w, 405, "method not allowed")
		return
	}
	certPath, cleanup1, err := saveUpload(w, r, "certificate", 2<<20)
	if err != nil {
		webError(w, 400, err.Error())
		return
	}
	defer cleanup1()
	rootPath, cleanup2, err := saveUpload(w, r, "root", 2<<20)
	if err != nil {
		webError(w, 400, err.Error())
		return
	}
	defer cleanup2()
	if err := ensureConfiguredRoot(rootPath); err != nil {
		webError(w, 400, err.Error())
		return
	}
	if err := authorizeValidator(certPath, rootPath); err != nil {
		webError(w, 400, err.Error())
		return
	}
	st, _, err := inspectWebChain()
	if err != nil {
		webError(w, 500, err.Error())
		return
	}
	webJSON(w, 201, map[string]any{"ok": true, "message": "Validator authorization event appended", "status": st})
}

func (a *webAPI) registerCert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webError(w, 405, "method not allowed")
		return
	}
	if err := requireAuthorizedValidator(); err != nil {
		webError(w, 403, "registration blocked: validator is not authorized: "+err.Error())
		return
	}
	certPath, c1, err := saveUpload(w, r, "certificate", 2<<20)
	if err != nil {
		webError(w, 400, err.Error())
		return
	}
	defer c1()
	intermediatePath, c2, err := saveUpload(w, r, "intermediate", 2<<20)
	if err != nil {
		webError(w, 400, err.Error())
		return
	}
	defer c2()
	rootPath, c3, err := saveUpload(w, r, "root", 2<<20)
	if err != nil {
		webError(w, 400, err.Error())
		return
	}
	defer c3()
	if err := ensureConfiguredRoot(rootPath); err != nil {
		webError(w, 400, err.Error())
		return
	}
	if err := registerCertificate(certPath, intermediatePath, rootPath); err != nil {
		webError(w, 400, err.Error())
		return
	}
	st, _, err := inspectWebChain()
	if err != nil {
		webError(w, 500, err.Error())
		return
	}
	webJSON(w, 201, map[string]any{"ok": true, "message": "Certificate event registered", "status": st})
}

func saveUpload(w http.ResponseWriter, r *http.Request, field string, maxBytes int64) (string, func(), error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(64<<10))
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		return "", nil, fmt.Errorf("multipart upload: %w", err)
	}
	file, header, err := r.FormFile(field)
	if err != nil {
		return "", nil, fmt.Errorf("missing upload field %q", field)
	}
	defer file.Close()
	if header.Size <= 0 || header.Size > maxBytes {
		return "", nil, fmt.Errorf("file %q size is invalid", field)
	}
	if filepath.Ext(strings.ToLower(header.Filename)) != ".pem" {
		return "", nil, fmt.Errorf("%s must be a .pem file", field)
	}
	tmp, err := os.CreateTemp("", "pqc-web-*.pem")
	if err != nil {
		return "", nil, err
	}
	path := tmp.Name()
	cleanup := func() { _ = os.Remove(path) }
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		cleanup()
		return "", nil, err
	}
	if _, err := io.Copy(tmp, io.LimitReader(file, maxBytes+1)); err != nil {
		tmp.Close()
		cleanup()
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

func (a *webAPI) certificates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		webError(w, 405, "method not allowed")
		return
	}
	chain, err := readChain()
	if err != nil {
		webError(w, 500, err.Error())
		return
	}
	items := make([]webCertificate, 0)
	for _, b := range chain {
		var ev webCertificate
		if json.Unmarshal([]byte(b.Data), &ev) == nil && ev.Type == "CERTIFICATE_ISSUED" {
			ev.Block = b.Index
			items = append(items, ev)
		}
	}
	webJSON(w, 200, map[string]any{"certificates": items})
}

func (a *webAPI) audit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		webError(w, 405, "method not allowed")
		return
	}
	chain, err := readChain()
	if err != nil {
		webError(w, 500, err.Error())
		return
	}
	items := make([]webAuditEvent, 0, len(chain))
	for _, b := range chain {
		var event map[string]any
		kind, summary := "BLOCK", b.Data
		if json.Unmarshal([]byte(b.Data), &event) == nil {
			if v, ok := event["type"].(string); ok {
				kind = v
			}
			if v, ok := event["validator_id"].(string); ok {
				summary = "Validator: " + v
			}
			if v, ok := event["certificate_sha256"].(string); ok {
				summary = "Certificate SHA-256: " + v
			}
		}
		if len(summary) > 180 {
			summary = summary[:180] + "…"
		}
		items = append(items, webAuditEvent{Block: b.Index, Timestamp: b.Timestamp, Type: kind, Summary: summary, Hash: b.Hash})
	}
	webJSON(w, 200, map[string]any{"events": items})
}
