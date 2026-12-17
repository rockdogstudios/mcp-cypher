package transport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func newMCPTestGateway(t *testing.T, scopes []string, dispatch func(context.Context, string, []byte, []byte) (int, []byte)) (*Gateway, string) {
	t.Helper()
	const token = "synthetic-mcp-descriptor-token"
	policy := OwnerPolicy{Mode: "local-bearer", Subject: "owner-sample", Resource: "https://correspondent.example/cypher"}
	sum := sha256.Sum256([]byte(token))
	grant, err := json.Marshal(map[string]any{
		"resource":   policy.Resource,
		"subject":    policy.Subject,
		"sha256":     hex.EncodeToString(sum[:]),
		"expires_at": time.Now().Add(time.Hour).Unix(),
		"scopes":     scopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewGateway(policy, grant, filepath.Join(t.TempDir(), "unused.sock"))
	if err != nil {
		t.Fatal(err)
	}
	if dispatch != nil {
		g.localDispatch = dispatch
	}
	return g, token
}

func mcpRPC(t *testing.T, g *Gateway, token, method string, params any) (int, map[string]any) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, g.owner.policy.Resource, bytes.NewReader(payload))
	req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-11-25")
	w := httptest.NewRecorder()
	g.ServeHTTP(w, req)
	var out map[string]any
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode rpc %s: %v (%s)", method, err, w.Body.String())
		}
	}
	return w.Code, out
}

func compileJSONSchema(t *testing.T, label string, raw any) *jsonschema.Schema {
	t.Helper()
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("%s marshal: %v", label, err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("%s unmarshal: %v", label, err)
	}
	c := jsonschema.NewCompiler()
	url := "urn:cypher:test:" + label
	if err := c.AddResource(url, doc); err != nil {
		t.Fatalf("%s add resource: %v", label, err)
	}
	s, err := c.Compile(url)
	if err != nil {
		t.Fatalf("%s compile: %v", label, err)
	}
	return s
}

func assertAllFieldsDescribed(t *testing.T, path string, node map[string]any) {
	t.Helper()
	if props, ok := node["properties"].(map[string]any); ok {
		for name, rawProp := range props {
			prop, ok := rawProp.(map[string]any)
			if !ok {
				t.Fatalf("%s.%s is not a schema object", path, name)
			}
			desc, _ := prop["description"].(string)
			if strings.TrimSpace(desc) == "" {
				t.Fatalf("%s.%s missing non-empty description", path, name)
			}
			assertAllFieldsDescribed(t, path+"."+name, prop)
		}
	}
	if items, ok := node["items"].(map[string]any); ok {
		assertAllFieldsDescribed(t, path+"[]", items)
	}
	if oneOf, ok := node["oneOf"].([]any); ok {
		for i, rawBranch := range oneOf {
			if branch, ok := rawBranch.(map[string]any); ok {
				assertAllFieldsDescribed(t, path+".oneOf["+string(rune('0'+i))+"]", branch)
			}
		}
	}
}

func TestMCPToolDescriptorsCompleteValidAndScoped(t *testing.T) {
	// 1. Registry parity: every exposed tool has a descriptor and vice versa.
	allTools := mcpTools()
	if len(allTools) != len(toolDescriptors) {
		t.Fatalf("mcpTools=%d toolDescriptors=%d mismatch", len(allTools), len(toolDescriptors))
	}
	for op := range allTools {
		if _, ok := toolDescriptors[op]; !ok {
			t.Fatalf("missing descriptor for op %q", op)
		}
	}

	// 2. Scope filtering remains strictly unchanged (no widened access).
	gNarrow, tokNarrow := newMCPTestGateway(t, []string{"identity.read"}, nil)
	code, narrowResp := mcpRPC(t, gNarrow, tokNarrow, "tools/list", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("narrow tools/list status %d", code)
	}
	narrowTools := narrowResp["result"].(map[string]any)["tools"].([]any)
	if len(narrowTools) != 1 || narrowTools[0].(map[string]any)["name"] != "cypher_identity" {
		t.Fatalf("narrow scope exposed unexpected tools: %v", narrowTools)
	}

	gMsgRead, tokMsgRead := newMCPTestGateway(t, []string{"messages.read"}, nil)
	code, msgReadResp := mcpRPC(t, gMsgRead, tokMsgRead, "tools/list", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("messages.read tools/list status %d", code)
	}
	var msgReadNames []string
	for _, rawTool := range msgReadResp["result"].(map[string]any)["tools"].([]any) {
		msgReadNames = append(msgReadNames, rawTool.(map[string]any)["name"].(string))
	}
	slices.Sort(msgReadNames)
	if !slices.Equal(msgReadNames, []string{"cypher_inbox", "cypher_messages", "cypher_read"}) {
		t.Fatalf("messages.read exposed unexpected tools: %v", msgReadNames)
	}

	// 3. Full-scope listing: every tool has title, plain description with scope,
	//    explicit annotations, and valid 2020-12 inputSchema + outputSchema.
	gAll, tokAll := newMCPTestGateway(t, supportedScopes(), nil)
	code, allResp := mcpRPC(t, gAll, tokAll, "tools/list", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("all tools/list status %d", code)
	}
	listed := allResp["result"].(map[string]any)["tools"].([]any)
	if len(listed) != len(allTools) {
		t.Fatalf("listed %d tools, want %d", len(listed), len(allTools))
	}

	inputCompiled := map[string]*jsonschema.Schema{}
	outputCompiled := map[string]*jsonschema.Schema{}
	for _, rawTool := range listed {
		tool := rawTool.(map[string]any)
		name := tool["name"].(string)
		op := strings.ReplaceAll(strings.TrimPrefix(name, "cypher_"), "_", "-")
		scope := mcpToolScope(op)

		title, _ := tool["title"].(string)
		if strings.TrimSpace(title) == "" {
			t.Fatalf("%s missing title", name)
		}
		desc, _ := tool["description"].(string)
		if !strings.Contains(desc, "Requires owner scope "+scope) {
			t.Fatalf("%s description missing exact required scope %q: %s", name, scope, desc)
		}
		ann, ok := tool["annotations"].(map[string]any)
		if !ok {
			t.Fatalf("%s missing annotations", name)
		}
		for _, hint := range []string{"title", "readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint"} {
			if _, present := ann[hint]; !present {
				t.Fatalf("%s missing annotation %q", name, hint)
			}
		}

		inSchema, ok := tool["inputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("%s missing inputSchema", name)
		}
		assertAllFieldsDescribed(t, name+".input", inSchema)
		inputCompiled[name] = compileJSONSchema(t, name+"-input", inSchema)

		outSchema, ok := tool["outputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("%s missing outputSchema", name)
		}
		assertAllFieldsDescribed(t, name+".output", outSchema)
		outputCompiled[name] = compileJSONSchema(t, name+"-output", outSchema)
	}

	// 4. Validate representative synthetic inputs and outputs (including null & union shapes)
	//    against every tool's compiled inputSchema and outputSchema.
	sampleIdentity := map[string]any{
		"version":     1,
		"type":        "identity",
		"id":          "id_sample_0123456789abcdef",
		"name":        "Alex Rivera",
		"description": "Personal correspondence",
		"endpoint":    "https://correspondent.example/cypher",
		"key_version": 1,
		"public_key":  "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	}
	sampleOffer := map[string]any{
		"version": 1,
		"type":    "enrollment_offer",
		"invitation": map[string]any{
			"version":    1,
			"type":       "invitation",
			"id":         "rel_sample_0123456789abcdef",
			"issuer":     sampleIdentity,
			"token":      "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB",
			"created_at": 1765929600,
			"expires_at": 1765933200,
		},
		"certificate": "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A",
		"proof":       "eyJhbGciOiJFZERTQSJ9.eyJzdWIiOiJzYW1wbGUifQ.c2lnbmF0dXJl",
	}
	sampleRes := map[string]any{
		"id":         "res_sample_0123456789abcdef",
		"label":      "Project overview PDF",
		"media_type": "application/pdf",
		"size":       1024,
		"sha256":     "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	}
	sampleMsg := map[string]any{
		"version":         1,
		"type":            "message",
		"id":              "msg_sample_0123456789abcdef",
		"relationship_id": "rel_sample_0123456789abcdef",
		"sender_id":       "id_sample_sender_0123456789",
		"recipient_id":    "id_sample_recip_01234567890",
		"created_at":      1765929600,
		"body":            "Hello from synthetic test.",
	}
	sampleRefMsg := map[string]any{
		"version":         1,
		"type":            "reference_message",
		"id":              "msg_sample_ref_0123456789ab",
		"relationship_id": "rel_sample_0123456789abcdef",
		"sender_id":       "id_sample_sender_0123456789",
		"recipient_id":    "id_sample_recip_01234567890",
		"created_at":      1765929600,
		"body":            "",
		"reference":       sampleRes,
	}

	sampleInputs := map[string][]map[string]any{
		"cypher_identity":          {{}},
		"cypher_events":            {{}, {"after": "0123456789abcdef0123456789abcdef", "limit": 25}},
		"cypher_contacts":          {{}, {"q": "Alex", "status": "active", "limit": 10}},
		"cypher_invitations":       {{}, {"after": "rel_sample_0123456789abcdef", "limit": 10}},
		"cypher_contact_label":     {{"relationship_id": "rel_sample_0123456789abcdef", "label": "Alex"}, {"relationship_id": "rel_sample_0123456789abcdef", "label": ""}},
		"cypher_cancel_invitation": {{"relationship_id": "rel_sample_0123456789abcdef"}},
		"cypher_messages":          {{}, {"relationship_id": "rel_sample_0123456789abcdef", "direction": "inbound", "read_state": "unread", "archive_state": "active", "delivery_state": "acknowledged", "q": "hello", "after": "10", "limit": 50}},
		"cypher_message_state":     {{"message_id": "msg_sample_0123456789abcdef", "action": "archive"}},
		"cypher_inbox":             {{}, {"after": "5", "limit": 20}},
		"cypher_read":              {{"message_id": "msg_sample_0123456789abcdef"}},
		"cypher_read_note":         {{"relationship_id": "rel_sample_0123456789abcdef"}},
		"cypher_note":              {{"relationship_id": "rel_sample_0123456789abcdef", "text": "Sample note"}},
		"cypher_resources":         {{}, {"limit": 10}},
		"cypher_resource_add":      {{"filename": "brief-v1.pdf", "label": "Project brief", "media_type": "application/pdf"}},
		"cypher_share_reference":   {{"relationship_id": "rel_sample_0123456789abcdef", "resource_id": "res_sample_0123456789abcdef", "body": ""}},
		"cypher_open_reference":    {{"message_id": "msg_sample_ref_0123456789ab"}},
		"cypher_revoke_reference":  {{"reference_id": "ref_sample_0123456789abcdef"}},
		"cypher_offer":             {{}},
		"cypher_offer_qr":          {{}},
		"cypher_decode_invitation": {{"code": "https://correspondent.example/cypher/v1/invite#BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"}, {"image_base64": "iVBORw0KGgo="}},
		"cypher_claim":             {{"offer": sampleOffer}},
		"cypher_claimant":          {{"relationship_id": "rel_sample_0123456789abcdef"}},
		"cypher_approve":           {{"relationship_id": "rel_sample_0123456789abcdef", "claimant": sampleIdentity}},
		"cypher_register":          {{"relationship_id": "rel_sample_0123456789abcdef"}},
		"cypher_block":             {{"relationship_id": "rel_sample_0123456789abcdef"}},
		"cypher_deliver_endpoint":  {{"relationship_id": "rel_sample_0123456789abcdef", "endpoint_epoch": 1}},
		"cypher_deliver_rotation":  {{"relationship_id": "rel_sample_0123456789abcdef", "key_version": 2}},
		"cypher_profile":           {{"relationship_id": "rel_sample_0123456789abcdef", "id": "prof_sample_0123456789abcdef", "base_revision": 1, "name": "Alex Rivera", "description": "Updated"}},
		"cypher_send":              {{"relationship_id": "rel_sample_0123456789abcdef", "body": "Hello!"}},
		"cypher_deliver":           {{"message_id": "msg_sample_0123456789abcdef"}},
	}

	sampleOutputs := map[string][]map[string]any{
		"cypher_identity": {sampleIdentity},
		"cypher_events": {{
			"items": []any{
				map[string]any{"cursor": "0123456789abcdef0123456789abcdef", "type": "connection.invitation_issued", "relationship_id": "rel_sample_0123456789abcdef", "recorded_at": 1765929600},
				map[string]any{"cursor": "fedcba9876543210fedcba9876543210", "type": "reference.revoked", "relationship_id": "rel_sample_0123456789abcdef", "message_id": "msg_sample_0123456789abcdef", "reference_id": "ref_sample_0123456789abcdef", "recorded_at": 1765929700},
			},
			"cursor":   "fedcba9876543210fedcba9876543210",
			"has_more": false,
		}},
		"cypher_contacts": {{
			"items": []any{map[string]any{"id": "rel_sample_0123456789abcdef", "peer_id": "id_sample_peer_0123456789ab", "shared_name": "Alex Rivera", "shared_description": "Personal", "status": "active", "profile_revision": 1, "label": ""}},
			"next":  nil,
		}},
		"cypher_invitations": {{
			"items": []any{
				map[string]any{"id": "rel_sample_0123456789abcdef", "direction": "issued", "expires_at": 1765933200, "stage": "issued", "peer_id": nil, "label": nil},
				map[string]any{"id": "rel_sample_0123456789abcde2", "direction": "received", "expires_at": nil, "stage": "awaiting_issuer", "peer_id": "id_sample_peer_0123456789ab", "label": "Alex"},
			},
			"next": "rel_sample_0123456789abcde2",
		}},
		"cypher_contact_label":     {{"relationship_id": "rel_sample_0123456789abcdef", "label": "Alex"}},
		"cypher_cancel_invitation": {{"relationship_id": "rel_sample_0123456789abcdef", "state": "cancelled"}, {"relationship_id": "rel_sample_0123456789abcdef", "state": "abandoned"}},
		"cypher_messages": {{
			"items": []any{
				map[string]any{"message": sampleMsg, "direction": "inbound", "read_at": nil, "received_at": 1765929650, "delivery_state": nil, "archived_at": nil},
				map[string]any{"message": sampleRefMsg, "direction": "outbound", "read_at": nil, "received_at": nil, "delivery_state": "queued", "archived_at": 1765929900},
			},
			"next": nil,
		}},
		"cypher_message_state": {{"message_id": "msg_sample_0123456789abcdef", "action": "archive"}},
		"cypher_inbox": {{
			"items": []any{
				map[string]any{"message": sampleMsg, "read_at": nil},
				map[string]any{"message": sampleRefMsg, "read_at": 1765929900},
			},
			"next": "2",
		}},
		"cypher_read":              {{"message_id": "msg_sample_0123456789abcdef", "read_at": 1765929900}},
		"cypher_read_note":         {{"relationship_id": "rel_sample_0123456789abcdef", "text": ""}},
		"cypher_note":              {{"state": "saved"}},
		"cypher_resources":         {{"items": []any{sampleRes}, "next": nil}},
		"cypher_resource_add":      {sampleRes},
		"cypher_share_reference":   {sampleRefMsg},
		"cypher_open_reference":    {{"version": 1, "type": "reference_content", "reference": sampleRes, "content": "SGVsbG8"}},
		"cypher_revoke_reference":  {{"reference_id": "ref_sample_0123456789abcdef", "state": "revoked"}},
		"cypher_offer":             {sampleOffer},
		"cypher_offer_qr":          {sampleOffer},
		"cypher_decode_invitation": {{"state": "review_required", "offer": sampleOffer}},
		"cypher_claim":             {{"relationship_id": "rel_sample_0123456789abcdef", "state": "claimed"}},
		"cypher_claimant":          {sampleIdentity},
		"cypher_approve":           {{"version": 1, "type": "relationship", "id": "rel_sample_0123456789abcdef", "issuer_id": "id_sample_issuer_0123456789", "claimant_id": "id_sample_claimant_01234567", "phase": "register", "name": "Alex Rivera", "description": "Personal"}},
		"cypher_register": {
			{"version": 1, "type": "relationship", "id": "rel_sample_0123456789abcdef", "issuer_id": "id_sample_issuer_0123456789", "claimant_id": "id_sample_claimant_01234567", "phase": "registered", "name": "Alex Rivera", "description": "Personal"},
			{"relationship_id": "rel_sample_0123456789abcdef", "state": "active"},
		},
		"cypher_block":            {{"state": "blocked"}},
		"cypher_deliver_endpoint": {{"relationship_id": "rel_sample_0123456789abcdef", "endpoint_epoch": 1}},
		"cypher_deliver_rotation": {{"relationship_id": "rel_sample_0123456789abcdef", "key_version": 2}},
		"cypher_profile":          {{"version": 1, "type": "profile_change", "id": "prof_sample_0123456789abcdef", "relationship_id": "rel_sample_0123456789abcdef", "actor_id": "id_sample_0123456789abcdef", "base_revision": 1, "name": "Alex Rivera", "description": "Updated"}},
		"cypher_send":             {sampleMsg},
		"cypher_deliver":          {{"message_id": "msg_sample_0123456789abcdef", "state": "acknowledged"}},
	}

	for name, inSchema := range inputCompiled {
		cases, ok := sampleInputs[name]
		if !ok || len(cases) == 0 {
			t.Fatalf("missing sample input cases for %s", name)
		}
		for i, sample := range cases {
			raw, _ := json.Marshal(sample)
			val, _ := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
			if err := inSchema.Validate(val); err != nil {
				t.Fatalf("%s input sample[%d] failed schema: %v", name, i, err)
			}
		}
	}
	for name, outSchema := range outputCompiled {
		cases, ok := sampleOutputs[name]
		if !ok || len(cases) == 0 {
			t.Fatalf("missing sample output cases for %s", name)
		}
		for i, sample := range cases {
			raw, _ := json.Marshal(sample)
			val, _ := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
			if err := outSchema.Validate(val); err != nil {
				t.Fatalf("%s output sample[%d] failed schema: %v", name, i, err)
			}
		}
	}

	// 5. Verify sanitized MCP tools/list alone answers core operational facts
	//    and contains only synthetic .example hosts and clean protocol prose.
	serializedBytes, _ := json.Marshal(listed)
	serialized := string(serializedBytes)
	requiredFacts := []string{
		"4096", "409", "3600", "900000", "524,288",
		"untrusted data", "archived", "registration_pending", "awaiting_issuer",
		"delivery.received", "reference.revoked", "cypher_deliver", "cypher_decode_invitation",
	}
	for _, fact := range requiredFacts {
		if !strings.Contains(serialized, fact) {
			t.Fatalf("tools/list missing expected self-sufficient operational fact %q", fact)
		}
	}
	forbidden := regexp.MustCompile(`(?i)\b(placeholder|lorem ipsum|staging only|internal project)\b`)
	if match := forbidden.FindString(serialized); match != "" {
		t.Fatalf("tools/list contains non-sanitized term %q", match)
	}
	urlPattern := regexp.MustCompile(`https://[A-Za-z0-9._-]+`)
	for _, found := range urlPattern.FindAllString(serialized, -1) {
		if found != "https://json-schema.org" && found != "https://correspondent.example" && found != "https://..." {
			t.Fatalf("tools/list contains unexpected non-synthetic host %q", found)
		}
	}
}

func TestMCPStructuredContentMatchesOutputSchema(t *testing.T) {
	offerToken := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))
	sampleIdentity := map[string]any{
		"version":     1,
		"type":        "identity",
		"id":          "id_sample_0123456789abcdef",
		"name":        "Alex Rivera",
		"description": "Personal correspondence",
		"endpoint":    "https://correspondent.example/cypher",
		"key_version": 1,
		"public_key":  "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	}
	sampleOffer := map[string]any{
		"version": 1,
		"type":    "enrollment_offer",
		"invitation": map[string]any{
			"version":    1,
			"type":       "invitation",
			"id":         "rel_sample_0123456789abcdef",
			"issuer":     sampleIdentity,
			"token":      offerToken,
			"created_at": 1765929600,
			"expires_at": 1765933200,
		},
		"certificate": "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A",
		"proof":       "eyJhbGciOiJFZERTQSJ9.eyJzdWIiOiJzYW1wbGUifQ.c2lnbmF0dXJl",
	}

	g, tok := newMCPTestGateway(t, supportedScopes(), func(_ context.Context, route string, _ []byte, _ []byte) (int, []byte) {
		switch route {
		case "owner/identity":
			b, _ := json.Marshal(sampleIdentity)
			return 200, b
		case "owner/offer-reference":
			b, _ := json.Marshal(sampleOffer)
			return 200, b
		case "owner/events":
			return 409, []byte(`{"error":"event cursor unavailable"}`)
		default:
			return 400, []byte(`{"error":"local operation refused"}`)
		}
	})

	_, listResp := mcpRPC(t, g, tok, "tools/list", map[string]any{})
	schemas := map[string]*jsonschema.Schema{}
	for _, rawTool := range listResp["result"].(map[string]any)["tools"].([]any) {
		tool := rawTool.(map[string]any)
		name := tool["name"].(string)
		schemas[name] = compileJSONSchema(t, "call-"+name, tool["outputSchema"])
	}

	// Success call: cypher_identity returns both TextContent and valid structuredContent.
	code, idResp := mcpRPC(t, g, tok, "tools/call", map[string]any{"name": "cypher_identity", "arguments": map[string]any{}})
	if code != http.StatusOK {
		t.Fatalf("cypher_identity call status %d", code)
	}
	idRes := idResp["result"].(map[string]any)
	if idRes["isError"] == true {
		t.Fatalf("unexpected error on cypher_identity: %v", idRes)
	}
	idContent := idRes["content"].([]any)
	if len(idContent) != 1 || idContent[0].(map[string]any)["type"] != "text" {
		t.Fatalf("unexpected cypher_identity content: %v", idContent)
	}
	scRaw, _ := json.Marshal(idRes["structuredContent"])
	scVal, _ := jsonschema.UnmarshalJSON(bytes.NewReader(scRaw))
	if err := schemas["cypher_identity"].Validate(scVal); err != nil {
		t.Fatalf("cypher_identity structuredContent failed outputSchema: %v", err)
	}

	// Success call with image + text: cypher_offer_qr preserves [image, text] AND sets valid structuredContent.
	code, qrResp := mcpRPC(t, g, tok, "tools/call", map[string]any{"name": "cypher_offer_qr", "arguments": map[string]any{}})
	if code != http.StatusOK {
		t.Fatalf("cypher_offer_qr call status %d", code)
	}
	qrRes := qrResp["result"].(map[string]any)
	qrContent := qrRes["content"].([]any)
	if len(qrContent) != 2 || qrContent[0].(map[string]any)["type"] != "image" || qrContent[1].(map[string]any)["type"] != "text" {
		t.Fatalf("unexpected cypher_offer_qr content: %v", qrContent)
	}
	qrRaw, _ := json.Marshal(qrRes["structuredContent"])
	qrVal, _ := jsonschema.UnmarshalJSON(bytes.NewReader(qrRaw))
	if err := schemas["cypher_offer_qr"].Validate(qrVal); err != nil {
		t.Fatalf("cypher_offer_qr structuredContent failed outputSchema: %v", err)
	}

	// Error call: cypher_events 409 sets isError=true and omits structuredContent.
	code, errResp := mcpRPC(t, g, tok, "tools/call", map[string]any{"name": "cypher_events", "arguments": map[string]any{"after": "0123456789abcdef0123456789abcdef"}})
	if code != http.StatusOK {
		t.Fatalf("cypher_events error call status %d", code)
	}
	errRes := errResp["result"].(map[string]any)
	if errRes["isError"] != true {
		t.Fatalf("expected isError=true on 409, got %v", errRes)
	}
	if _, hasSC := errRes["structuredContent"]; hasSC {
		t.Fatalf("error tool call must not emit structuredContent")
	}
}
