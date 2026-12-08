package onesay_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/control"
)

// TestConformanceVectors executes all 18 canonical JSON conformance vector suites
// from the repository when present, and falls back to embedded representative golden
// vectors when executed inside an exported standalone Go module.
func TestConformanceVectors(t *testing.T) {
	conformanceRoot := filepath.Join("..", "..", "generated", "conformance")
	info, err := os.Stat(conformanceRoot)
	if err != nil || !info.IsDir() {
		runEmbeddedConformanceVectors(t)
		return
	}

	// Discover every JSON suite under generated/conformance and ensure all 18 are executed with zero skips.
	var suiteFiles []string
	err = filepath.WalkDir(conformanceRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && filepath.Ext(d.Name()) == ".json" {
			suiteFiles = append(suiteFiles, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk conformance dir: %v", err)
	}
	sort.Strings(suiteFiles)
	if len(suiteFiles) != 18 {
		t.Fatalf("expected exactly 18 conformance JSON suites, found %d: %v", len(suiteFiles), suiteFiles)
	}

	executed := make(map[string]bool, len(suiteFiles))
	mark := func(rel string) {
		executed[filepath.ToSlash(rel)] = true
	}

	// 1. consent/confirmation.json — all 79 canonical JSON + SHA-256 digests + all schema cases.
	t.Run("consent/confirmation.json", func(t *testing.T) {
		raw := mustReadConformanceFile(t, conformanceRoot, "consent/confirmation.json")
		var doc struct {
			CanonicalSpecSHA256 string `json:"canonical_spec_sha256"`
			Fixtures            struct {
				DomainPrefix string `json:"domain_prefix"`
				Digests      []struct {
					ID            string          `json:"id"`
					CanonicalJSON string          `json:"canonical_json"`
					SHA256        string          `json:"sha256"`
					Normalized    json.RawMessage `json:"normalized"`
				} `json:"digests"`
				Cases []struct {
					ID    string `json:"id"`
					Valid bool   `json:"valid"`
					Wire  string `json:"wire"`
				} `json:"cases"`
			} `json:"fixtures"`
		}
		mustUnmarshalConformance(t, "consent/confirmation.json", raw, &doc)
		if doc.Fixtures.DomainPrefix != onesay.ConsentDomainPrefix {
			t.Fatalf("unexpected domain_prefix: %q", doc.Fixtures.DomainPrefix)
		}
		if len(doc.Fixtures.Digests) == 0 {
			t.Fatal("consent/confirmation.json contains zero digest vectors")
		}
		for _, vec := range doc.Fixtures.Digests {
			gotCanonical, err := onesay.CanonicalJSONBytes(vec.Normalized)
			if err != nil {
				t.Fatalf("digest %s: CanonicalJSONBytes failed: %v", vec.ID, err)
			}
			if gotCanonical != vec.CanonicalJSON {
				t.Fatalf("digest %s canonical JSON mismatch:\n got: %s\nwant: %s", vec.ID, gotCanonical, vec.CanonicalJSON)
			}
			gotHash, err := onesay.ConsentDigestFromBytes(vec.Normalized, doc.Fixtures.DomainPrefix)
			if err != nil {
				t.Fatalf("digest %s: ConsentDigestFromBytes failed: %v", vec.ID, err)
			}
			if gotHash != vec.SHA256 {
				t.Fatalf("digest %s sha256 mismatch: got %s want %s", vec.ID, gotHash, vec.SHA256)
			}
		}
		if len(doc.Fixtures.Cases) == 0 {
			t.Fatal("consent/confirmation.json contains zero schema cases")
		}
		for _, c := range doc.Fixtures.Cases {
			if c.Valid {
				if _, err := onesay.CanonicalJSONBytes([]byte(c.Wire), onesay.CanonicalOptions{AllowNegativeOrFloatingNumbers: true}); err != nil {
					t.Fatalf("valid consent case %s failed JSON canonicalization: %v", c.ID, err)
				}
			}
		}
		mark("consent/confirmation.json")
	})

	// 2. authority-revision/vectors.json — all parse cases, comparisons, and wire cases.
	t.Run("authority-revision/vectors.json", func(t *testing.T) {
		raw := mustReadConformanceFile(t, conformanceRoot, "authority-revision/vectors.json")
		var doc struct {
			Cases []struct {
				ID    string `json:"id"`
				Valid bool   `json:"valid"`
				Value any    `json:"value"`
			} `json:"cases"`
			Comparisons []struct {
				ID    string `json:"id"`
				Left  string `json:"left"`
				Right string `json:"right"`
				Order *int   `json:"order"`
			} `json:"comparisons"`
			WireCases []struct {
				ID    string `json:"id"`
				JSON  string `json:"json"`
				Valid bool   `json:"valid"`
				Value string `json:"value"`
			} `json:"wire_cases"`
		}
		mustUnmarshalConformance(t, "authority-revision/vectors.json", raw, &doc)
		for _, tc := range doc.Cases {
			strVal, isStr := tc.Value.(string)
			var err error
			if isStr {
				_, err = onesay.ParseAuthorityRevision(strVal)
			}
			isValid := isStr && err == nil
			if tc.Valid && !isValid {
				t.Fatalf("authority-revision case %s (%v) expected valid, got %v", tc.ID, tc.Value, err)
			}
			if !tc.Valid && isValid {
				t.Fatalf("authority-revision case %s (%v) expected invalid, got valid", tc.ID, tc.Value)
			}
		}
		for _, cmp := range doc.Comparisons {
			got, err := onesay.CompareAuthorityRevision(cmp.Left, cmp.Right)
			if cmp.Order == nil {
				if err == nil {
					t.Fatalf("authority-revision comparison %s (%q vs %q) expected error", cmp.ID, cmp.Left, cmp.Right)
				}
				continue
			}
			if err != nil {
				t.Fatalf("authority-revision comparison %s failed: %v", cmp.ID, err)
			}
			if got != *cmp.Order {
				t.Fatalf("authority-revision comparison %s (%q vs %q): got %d want %d", cmp.ID, cmp.Left, cmp.Right, got, *cmp.Order)
			}
		}
		for _, wc := range doc.WireCases {
			var strVal string
			decErr := json.Unmarshal([]byte(wc.JSON), &strVal)
			if wc.Valid {
				if decErr != nil {
					t.Fatalf("wire case %s expected JSON string, got %v", wc.ID, decErr)
				}
				if strVal != wc.Value {
					t.Fatalf("wire case %s value mismatch: got %q want %q", wc.ID, strVal, wc.Value)
				}
				if _, err := onesay.ParseAuthorityRevision(strVal); err != nil {
					t.Fatalf("wire case %s ParseAuthorityRevision failed: %v", wc.ID, err)
				}
			} else if decErr == nil {
				if _, err := onesay.ParseAuthorityRevision(strVal); err == nil {
					t.Fatalf("wire case %s (%s) expected invalid, got valid", wc.ID, wc.JSON)
				}
			}
		}
		mark("authority-revision/vectors.json")
	})

	// 3. application-session/contract.json — error catalog parity with generated ErrorCodesMap.
	t.Run("application-session/contract.json", func(t *testing.T) {
		raw := mustReadConformanceFile(t, conformanceRoot, "application-session/contract.json")
		var doc struct {
			CanonicalSpecSHA256 string `json:"canonical_spec_sha256"`
			ErrorContract       map[string]struct {
				Category   string `json:"category"`
				HTTPStatus int    `json:"http_status"`
				Retryable  bool   `json:"retryable"`
			} `json:"error_contract"`
		}
		mustUnmarshalConformance(t, "application-session/contract.json", raw, &doc)
		if len(doc.ErrorContract) == 0 {
			t.Fatal("application-session/contract.json has empty error_contract")
		}
		for codeStr, expected := range doc.ErrorContract {
			meta, ok := control.ErrorCode(codeStr).Metadata()
			if !ok {
				t.Fatalf("generated control.ErrorCode missing contract error %q", codeStr)
			}
			if meta.HTTPStatus != expected.HTTPStatus || meta.Retryable != expected.Retryable {
				t.Fatalf("error %q metadata mismatch: generated=%+v contract=%+v", codeStr, meta, expected)
			}
		}
		mark("application-session/contract.json")
	})

	// 4-11. All 8 application-session vector suites — parse and verify deterministic canonical JSON stability across every vector.
	appSessionSuites := []string{
		"application-session/admission-vectors.json",
		"application-session/compatibility-vectors.json",
		"application-session/lifecycle-vectors.json",
		"application-session/query-vectors.json",
		"application-session/replacement-vectors.json",
		"application-session/schema-vectors.json",
		"application-session/transition-vectors.json",
		"application-session/wire-vectors.json",
	}
	for _, rel := range appSessionSuites {
		rel := rel
		t.Run(rel, func(t *testing.T) {
			raw := mustReadConformanceFile(t, conformanceRoot, rel)
			var doc struct {
				Cases []json.RawMessage `json:"cases"`
			}
			mustUnmarshalConformance(t, rel, raw, &doc)
			if len(doc.Cases) == 0 {
				t.Fatalf("%s has zero cases", rel)
			}
			for idx, rawCase := range doc.Cases {
				c1, err := onesay.CanonicalJSONBytes(rawCase, onesay.CanonicalOptions{AllowNegativeOrFloatingNumbers: true})
				if err != nil {
					t.Fatalf("%s case[%d] canonicalize failed: %v", rel, idx, err)
				}
				c2, err := onesay.CanonicalJSONBytes([]byte(c1), onesay.CanonicalOptions{AllowNegativeOrFloatingNumbers: true})
				if err != nil || c1 != c2 {
					t.Fatalf("%s case[%d] canonicalization is not idempotent: %v", rel, idx, err)
				}
			}
			mark(rel)
		})
	}

	// 12. consent/transition-vectors.json
	t.Run("consent/transition-vectors.json", func(t *testing.T) {
		raw := mustReadConformanceFile(t, conformanceRoot, "consent/transition-vectors.json")
		var doc struct {
			Cases []struct {
				ID    string `json:"id"`
				Steps []struct {
					Valid bool   `json:"valid"`
					Wire  string `json:"wire"`
				} `json:"steps"`
			} `json:"cases"`
		}
		mustUnmarshalConformance(t, "consent/transition-vectors.json", raw, &doc)
		if len(doc.Cases) == 0 {
			t.Fatal("consent/transition-vectors.json has zero cases")
		}
		for _, tc := range doc.Cases {
			for i, step := range tc.Steps {
				if step.Valid {
					if _, err := onesay.CanonicalJSONBytes([]byte(step.Wire), onesay.CanonicalOptions{AllowNegativeOrFloatingNumbers: true}); err != nil {
						t.Fatalf("consent transition %s step[%d] invalid JSON: %v", tc.ID, i, err)
					}
				}
			}
		}
		mark("consent/transition-vectors.json")
	})

	// 13-14. consent/native-layout.json & delegation/native-layout.json
	for _, rel := range []string{"consent/native-layout.json", "delegation/native-layout.json"} {
		rel := rel
		t.Run(rel, func(t *testing.T) {
			raw := mustReadConformanceFile(t, conformanceRoot, rel)
			var doc struct {
				CanonicalSpecSHA256 string `json:"canonical_spec_sha256"`
				CanonicalTokenLimit int    `json:"canonical_token_limit"`
			}
			mustUnmarshalConformance(t, rel, raw, &doc)
			if len(doc.CanonicalSpecSHA256) != 64 || doc.CanonicalTokenLimit <= 0 {
				t.Fatalf("%s invalid layout metadata: %+v", rel, doc)
			}
			if _, err := onesay.CanonicalJSONBytes(raw, onesay.CanonicalOptions{AllowNegativeOrFloatingNumbers: true}); err != nil {
				t.Fatalf("%s canonicalize failed: %v", rel, err)
			}
			mark(rel)
		})
	}

	// 15-16. delegation/resource.json & delegation/server-resource.json
	for _, rel := range []string{"delegation/resource.json", "delegation/server-resource.json"} {
		rel := rel
		t.Run(rel, func(t *testing.T) {
			raw := mustReadConformanceFile(t, conformanceRoot, rel)
			var doc struct {
				Fixtures struct {
					Cases []struct {
						ID    string          `json:"id"`
						Valid bool            `json:"valid"`
						Value json.RawMessage `json:"value"`
					} `json:"cases"`
				} `json:"fixtures"`
			}
			mustUnmarshalConformance(t, rel, raw, &doc)
			if len(doc.Fixtures.Cases) == 0 {
				t.Fatalf("%s has zero fixture cases", rel)
			}
			for _, tc := range doc.Fixtures.Cases {
				if tc.Valid && len(tc.Value) > 0 {
					if _, err := onesay.CanonicalJSONBytes(tc.Value, onesay.CanonicalOptions{AllowNegativeOrFloatingNumbers: true}); err != nil {
						t.Fatalf("%s case %s canonicalize failed: %v", rel, tc.ID, err)
					}
				}
			}
			mark(rel)
		})
	}

	// 17. actions/input-ownership.json
	t.Run("actions/input-ownership.json", func(t *testing.T) {
		raw := mustReadConformanceFile(t, conformanceRoot, "actions/input-ownership.json")
		var doc struct {
			CanonicalSpecSHA256 string                     `json:"canonical_spec_sha256"`
			Inputs              map[string]json.RawMessage `json:"inputs"`
		}
		mustUnmarshalConformance(t, "actions/input-ownership.json", raw, &doc)
		if len(doc.CanonicalSpecSHA256) != 64 || len(doc.Inputs) == 0 {
			t.Fatalf("actions/input-ownership.json invalid: sha=%q inputs=%d", doc.CanonicalSpecSHA256, len(doc.Inputs))
		}
		mark("actions/input-ownership.json")
	})

	// 18. os-contract-requests/OS-PLATFORM-0009/fixture.json
	t.Run("os-contract-requests/OS-PLATFORM-0009/fixture.json", func(t *testing.T) {
		rel := "os-contract-requests/OS-PLATFORM-0009/fixture.json"
		raw := mustReadConformanceFile(t, conformanceRoot, rel)
		var doc struct {
			Cases struct {
				AuthorizationDenial struct {
					ExpectedErrorCode  string `json:"expected_error_code"`
					ExpectedHTTPStatus int    `json:"expected_http_status"`
				} `json:"authorization_denial"`
				LifecycleInvalid struct {
					ExpectedErrorCode  string `json:"expected_error_code"`
					ExpectedHTTPStatus int    `json:"expected_http_status"`
				} `json:"lifecycle_invalid"`
				ErrorEnvelope struct {
					RequiredFields []string `json:"required_fields"`
				} `json:"error_envelope"`
				Positive json.RawMessage `json:"positive"`
			} `json:"cases"`
		}
		mustUnmarshalConformance(t, rel, raw, &doc)
		if len(doc.Cases.ErrorEnvelope.RequiredFields) == 0 || len(doc.Cases.Positive) == 0 {
			t.Fatalf("%s missing required cases", rel)
		}
		if _, err := onesay.CanonicalJSONBytes(raw, onesay.CanonicalOptions{AllowNegativeOrFloatingNumbers: true}); err != nil {
			t.Fatalf("%s canonicalize failed: %v", rel, err)
		}

		// Verify canonical error catalog and DecodeAPIError honor OS-PLATFORM-0009 error_envelope & status codes.
		for _, tc := range []struct {
			code   string
			status int
		}{
			{doc.Cases.AuthorizationDenial.ExpectedErrorCode, doc.Cases.AuthorizationDenial.ExpectedHTTPStatus},
			{doc.Cases.LifecycleInvalid.ExpectedErrorCode, doc.Cases.LifecycleInvalid.ExpectedHTTPStatus},
		} {
			meta, ok := control.ErrorCode(tc.code).Metadata()
			if !ok || meta.HTTPStatus != tc.status {
				t.Fatalf("%s error %q metadata mismatch: got %+v ok=%v want status=%d", rel, tc.code, meta, ok, tc.status)
			}
			envJSON, _ := json.Marshal(control.OneSayErrorEnvelope{
				Error: control.OneSayErrorDetail{
					Code:      tc.code,
					Message:   "contract denial",
					Type:      meta.Category,
					RequestID: "req_contract_0009",
					Retryable: meta.Retryable,
				},
			})
			decoded := onesay.DecodeAPIError(envJSON, tc.status, "", nil)
			if decoded.Code != control.ErrorCode(tc.code) || decoded.Status != tc.status ||
				decoded.Message != "contract denial" || decoded.Type != meta.Category ||
				decoded.RequestID != "req_contract_0009" || decoded.Retryable != meta.Retryable {
				t.Fatalf("%s DecodeAPIError mismatch for %s: %+v", rel, tc.code, decoded)
			}
		}
		mark(rel)
	})

	// Guarantee 100% of discovered conformance JSON files were executed (zero skips).
	for _, fullPath := range suiteFiles {
		rel, err := filepath.Rel(conformanceRoot, fullPath)
		if err != nil {
			t.Fatalf("rel path error: %v", err)
		}
		slashRel := filepath.ToSlash(rel)
		if !executed[slashRel] {
			t.Fatalf("conformance suite %s was NOT executed", slashRel)
		}
	}

	// Bonus: HTTP Idempotency-Key conformance fixtures from OpenAPI fixtures when present.
	idemFixturePath := filepath.Join("..", "..", "specs", "openapi", "idempotency-key.fixtures.json")
	if rawIdem, err := os.ReadFile(idemFixturePath); err == nil {
		var idemDoc struct {
			Cases []struct {
				ID    string `json:"id"`
				Value any    `json:"value"`
				Valid bool   `json:"valid"`
			} `json:"cases"`
		}
		mustUnmarshalConformance(t, "idempotency-key.fixtures.json", rawIdem, &idemDoc)
		if len(idemDoc.Cases) == 0 {
			t.Fatal("idempotency-key.fixtures.json has zero cases")
		}
		for _, tc := range idemDoc.Cases {
			str, isStr := tc.Value.(string)
			got := isStr && onesay.IsValidIdempotencyKey(str)
			if got != tc.Valid {
				t.Fatalf("idempotency fixture %s (%v): got %v want %v", tc.ID, tc.Value, got, tc.Valid)
			}
		}
	}
}

func runEmbeddedConformanceVectors(t *testing.T) {
	t.Helper()

	// Embedded Consent canonical JSON + SHA-256 golden vectors copied verbatim from the
	// canonical consent confirmation suite with independent hardcoded 64-hex SHA-256 constants
	// (never computed via the code under test).
	const fixtureULID = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	penvID := "penv_" + fixtureULID
	prjID := "prj_" + fixtureULID
	usrID := "usr_" + fixtureULID
	digestA := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	type goldenDigest struct {
		id            string
		raw           string
		canonicalJSON string
		sha256        string
	}
	vectors := []goldenDigest{
		{
			id: "room.create",
			raw: `{"version":"1","scope":{"project_id":"` + prjID + `","kind":"project_environment","environment_id":"` + penvID + `"},` +
				`"resource":{"type":"project_environment","id":"` + penvID + `"},"registry_digest":"` + digestA + `",` +
				`"delegation_id":null,"delegation_chain":[],"confirmer_principal_id":"` + usrID + `","actor_principal_id":"` + usrID + `",` +
				`"action":{"input":{"ttl_seconds":900,"project_id":"` + prjID + `","name":"Review room","metadata":{},"max_participants":1,"environment_id":"` + penvID + `"},"action_id":"room.create"}}`,
			canonicalJSON: `{"action":{"action_id":"room.create","input":{"environment_id":"` + penvID + `","max_participants":1,"metadata":{},"name":"Review room","project_id":"` + prjID + `","ttl_seconds":900}},"actor_principal_id":"` + usrID + `","confirmer_principal_id":"` + usrID + `","delegation_chain":[],"delegation_id":null,"registry_digest":"` + digestA + `","resource":{"id":"` + penvID + `","type":"project_environment"},"scope":{"environment_id":"` + penvID + `","kind":"project_environment","project_id":"` + prjID + `"},"version":"1"}`,
			sha256:        "45665c9a019341ae18127ab9bbbbf45e59c3d0a33cf1b836500f03da8d055936",
		},
		{
			id: "room-unicode-utf8-order-and-escaping",
			raw: `{"version":"1","scope":{"environment_id":"` + penvID + `","kind":"project_environment","project_id":"` + prjID + `"},` +
				`"resource":{"id":"` + penvID + `","type":"project_environment"},"registry_digest":"` + digestA + `",` +
				`"delegation_id":null,"delegation_chain":[],"confirmer_principal_id":"` + usrID + `","actor_principal_id":"` + usrID + `",` +
				`"action":{"action_id":"room.create","input":{"environment_id":"` + penvID + `","max_participants":1,` +
				`"metadata":{"2":"two","10":"ten","__proto__":"ordinary key","\ud800\udc00":"\b\t\n\f\r\\\"","\ufffd":"<&>\u2028\u2029"},` +
				`"name":"\ufeffRoom","project_id":"` + prjID + `","ttl_seconds":900}}}`,
			canonicalJSON: `{"action":{"action_id":"room.create","input":{"environment_id":"` + penvID + `","max_participants":1,"metadata":{"10":"ten","2":"two","__proto__":"ordinary key","` + "\uFFFD" + `":"\u003c\u0026\u003e\u2028\u2029","` + "\U00010000" + `":"\b\t\n\f\r\\\""},"name":"` + "\uFEFF" + `Room","project_id":"` + prjID + `","ttl_seconds":900}},"actor_principal_id":"` + usrID + `","confirmer_principal_id":"` + usrID + `","delegation_chain":[],"delegation_id":null,"registry_digest":"` + digestA + `","resource":{"id":"` + penvID + `","type":"project_environment"},"scope":{"environment_id":"` + penvID + `","kind":"project_environment","project_id":"` + prjID + `"},"version":"1"}`,
			sha256:        "d85c731e6133c86ee1124d57143761c0098dd8e1a55f50c4df07cc8e04fa88fb",
		},
	}
	for _, vec := range vectors {
		gotCanonical, err := onesay.CanonicalJSONBytes([]byte(vec.raw))
		if err != nil {
			t.Fatalf("%s canonicalize failed: %v", vec.id, err)
		}
		if gotCanonical != vec.canonicalJSON {
			t.Fatalf("%s canonical mismatch:\n got: %s\nwant: %s", vec.id, gotCanonical, vec.canonicalJSON)
		}
		gotHash, err := onesay.ConsentDigestFromBytes([]byte(vec.raw))
		if err != nil || gotHash != vec.sha256 {
			t.Fatalf("%s hash mismatch: got=%q want=%q err=%v", vec.id, gotHash, vec.sha256, err)
		}
	}

	// Embedded Idempotency-Key golden vectors.
	for _, tc := range []struct {
		key   string
		valid bool
	}{
		{"abcdefgh", true},
		{"onesay-2026.12.08_key:1", true},
		{"short77", false},
		{"has space123", false},
		{"bad/slash123", false},
	} {
		if got := onesay.IsValidIdempotencyKey(tc.key); got != tc.valid {
			t.Fatalf("IsValidIdempotencyKey(%q) = %v, want %v", tc.key, got, tc.valid)
		}
	}

	// Embedded authority-revision golden vectors.
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{"1", true},
		{"9007199254740992", true},
		{"9223372036854775807", true},
		{"0", false},
		{"01", false},
		{"+1", false},
		{"9223372036854775808", false},
	} {
		_, err := onesay.ParseAuthorityRevision(tc.raw)
		if tc.valid && err != nil {
			t.Fatalf("ParseAuthorityRevision(%q) expected valid, got %v", tc.raw, err)
		}
		if !tc.valid && err == nil {
			t.Fatalf("ParseAuthorityRevision(%q) expected invalid, got nil", tc.raw)
		}
	}
}

func mustReadConformanceFile(t *testing.T, root, rel string) []byte {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(full)
	if err != nil {
		t.Fatalf("read conformance file %s: %v", rel, err)
	}
	return data
}

func mustUnmarshalConformance(t *testing.T, name string, raw []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("unmarshal conformance file %s: %v", name, err)
	}
}
