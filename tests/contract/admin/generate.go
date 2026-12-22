//go:build ignore

// Generate the M2-only wire contract from the reviewed DTOs. No M5 API is specified.
package main

import (
	"encoding/json"
	"hybrid-ai-gateway/internal/catalog"
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/governance"
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/routing/db"
	"os"
	"reflect"
	"strings"
	"time"
)

type obj = map[string]any

func schema(t reflect.Type) obj {
	if t == reflect.TypeOf(time.Time{}) {
		return obj{"type": "string", "format": "date-time"}
	}
	if t.Kind() == reflect.Pointer {
		return obj{"anyOf": []any{schema(t.Elem()), obj{"type": "null"}}}
	}
	switch t.Kind() {
	case reflect.String:
		return obj{"type": "string"}
	case reflect.Bool:
		return obj{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return obj{"type": "integer"}
	case reflect.Slice:
		return obj{"anyOf": []any{obj{"type": "array", "items": schema(t.Elem())}, obj{"type": "null"}}}
	case reflect.Struct:
		props := obj{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := f.Tag.Get("json")
			parts := strings.Split(tag, ",")
			name := parts[0]
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			props[name] = schema(f.Type)
			if !strings.Contains(tag, "omitempty") {
				required = append(required, name)
			}
		}
		return obj{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	default:
		panic(t.String())
	}
}
func ref(n string) obj { return obj{"$ref": "#/components/schemas/" + n} }
func fields(p obj, required ...string) obj {
	return obj{"type": "object", "properties": p, "required": required, "additionalProperties": false}
}
func main() {
	s := obj{}
	for n, v := range map[string]any{"Tenant": tenant.Tenant{}, "Project": tenant.Project{}, "Key": identity.Key{}, "Provider": catalog.Provider{}, "Credential": catalog.CredentialReference{}, "Model": catalog.Model{}, "ModelVersion": catalog.ModelVersion{}, "Endpoint": catalog.Endpoint{}, "Pricing": catalog.Pricing{}, "Policy": governance.Policy{}, "PolicyVersion": governance.Version{}, "PolicySpec": configuration.PolicySpec{}, "Alias": governance.Alias{}, "Capabilities": inference.Capabilities{}, "AuditEvent": db.ListAuditEventsRow{}} {
		s[n] = schema(reflect.TypeOf(v))
	}
	s["ModelVersion"].(obj)["properties"].(obj)["supported_parameters"] = obj{"type": "array", "items": obj{"type": "string"}}
	s["ModelVersion"].(obj)["required"] = append(s["ModelVersion"].(obj)["required"].([]string), "supported_parameters")
	str := obj{"type": "string"}
	integer := obj{"type": "integer"}
	boolean := obj{"type": "boolean"}
	s["NameRequest"] = fields(obj{"name": str}, "name")
	s["UpdateRequest"] = fields(obj{"name": str, "active": boolean}, "name", "active")
	s["IssueRequest"] = schema(reflect.TypeOf(identity.IssueRequest{}))
	s["IssueRequest"].(obj)["required"] = []string{"scopes"}
	s["IssuedKey"] = fields(obj{"key": ref("Key"), "secret": str}, "key", "secret")
	s["StateRequest"] = fields(obj{"revision": integer, "active": boolean}, "revision", "active")
	s["VisibilityRequest"] = fields(obj{"revision": integer, "visible": boolean}, "revision", "visible")
	s["CreatePolicy"] = fields(obj{"name": str, "project_id": str}, "name")
	s["CreatePolicyVersion"] = fields(obj{"expected_revision": integer, "spec": ref("PolicySpec")}, "expected_revision", "spec")
	s["CreatedPolicyVersion"] = fields(obj{"policy": ref("Policy"), "version": ref("PolicyVersion")}, "policy", "version")
	s["PublishRequest"] = fields(obj{"expected_revision": integer, "version_id": str}, "expected_revision", "version_id")
	s["RevokeRequest"] = fields(obj{"expected_revision": integer}, "expected_revision")
	s["Error"] = fields(obj{"error": fields(obj{"code": str, "message": str, "operation_id": str, "resource_id": str}, "code", "message")}, "error")
	s["PolicyError"] = obj{"oneOf": []any{ref("Error"), fields(obj{"error": obj{"enum": []string{"policy_conflict", "policy_snapshot_unavailable"}}}, "error")}}
	s["TargetHistory"] = fields(obj{"provider": ref("Provider"), "model": ref("Model"), "version": ref("ModelVersion"), "endpoint": ref("Endpoint")}, "provider", "model", "version", "endpoint")
	page := func(n, item string, cursor, public bool) {
		p := obj{"data": obj{"anyOf": []any{obj{"type": "array", "items": ref(item)}, obj{"type": "null"}}}}
		req := []string{"data"}
		if public {
			p["object"] = obj{"const": "list"}
			req = append(req, "object")
		} else {
			p["limit"] = obj{"const": 100}
			req = append(req, "limit")
		}
		if cursor {
			p["next_after"] = str
		}
		s[n] = fields(p, req...)
	}
	page("ProjectPage", "Project", false, false)
	page("KeyPage", "Key", false, false)
	page("AuditPage", "AuditEvent", false, false)
	page("AliasPage", "Alias", true, true)
	paths := obj{}
	add := func(method, path, scope, request, response string, status int, policy bool, queries ...string) {
		params := []any{}
		for _, seg := range strings.Split(path, "/") {
			if strings.HasPrefix(seg, "{") {
				params = append(params, obj{"in": "path", "name": strings.Trim(seg, "{}"), "required": true, "schema": str})
			}
		}
		for _, q := range queries {
			params = append(params, obj{"in": "query", "name": q, "schema": str})
		}
		errName := "Error"
		if policy {
			errName = "PolicyError"
		}
		responses := obj{}
		for _, code := range []string{"400", "401", "403", "404", "409", "503"} {
			responses[code] = obj{"description": "Request denied, conflict or unavailable; outcome_unknown must be reconciled before retry", "content": obj{"application/json": obj{"schema": ref(errName)}}}
		}
		code := "200"
		if status == 201 {
			code = "201"
		}
		if status == 204 {
			code = "204"
		}
		res := obj{"description": "Success; responses are private and no-store"}
		if response != "" {
			res["content"] = obj{"application/json": obj{"schema": ref(response)}}
		}
		responses[code] = res
		op := obj{"summary": method + " " + path, "x-required-scope": scope, "parameters": params, "responses": responses}
		if request != "" {
			op["requestBody"] = obj{"required": true, "content": obj{"application/json": obj{"schema": ref(request)}}}
		}
		if paths[path] == nil {
			paths[path] = obj{}
		}
		paths[path].(obj)[strings.ToLower(method)] = op
	}
	add("GET", "/admin/v1/tenant", "identity:read", "", "Tenant", 200, false)
	add("PATCH", "/admin/v1/tenant", "tenant:write", "UpdateRequest", "Tenant", 200, false)
	add("GET", "/admin/v1/projects", "identity:read", "", "ProjectPage", 200, false)
	add("POST", "/admin/v1/projects", "projects:write", "NameRequest", "Project", 201, false)
	add("PATCH", "/admin/v1/projects/{id}", "projects:write", "UpdateRequest", "Project", 200, false)
	add("GET", "/admin/v1/api-keys", "identity:read", "", "KeyPage", 200, false)
	add("POST", "/admin/v1/api-keys", "keys:write", "IssueRequest", "IssuedKey", 201, false)
	add("POST", "/admin/v1/api-keys/{id}/rotate", "keys:write", "", "IssuedKey", 201, false)
	add("DELETE", "/admin/v1/api-keys/{id}", "keys:write", "", "", 204, false)
	for _, r := range []struct {
		path, out string
		props     obj
		required  []string
	}{
		{"providers", "Provider", obj{"name": str, "kind": obj{"enum": []string{"openai", "anthropic", "gemini", "vllm", "sglang", "ollama", "openai-compatible"}}}, []string{"name", "kind"}},
		{"provider-credentials", "Credential", obj{"provider_id": str, "reference": str}, []string{"provider_id", "reference"}},
		{"models", "Model", obj{"provider_id": str, "project_id": str, "name": str, "capabilities": ref("Capabilities"), "visible": boolean}, []string{"provider_id", "name", "capabilities"}},
		{"model-versions", "ModelVersion", obj{"model_id": str, "version": str, "upstream_model": str, "capabilities": ref("Capabilities"), "usage_reporting": str}, []string{"model_id", "version", "upstream_model", "capabilities", "usage_reporting"}},
		{"endpoints", "Endpoint", obj{"version_id": str, "credential_id": str, "base_url": str, "policy_id": str, "region": str, "capacity_domain": str, "capabilities": ref("Capabilities"), "usage_reporting": str}, []string{"version_id", "base_url", "policy_id", "region", "capacity_domain", "capabilities", "usage_reporting"}},
		{"model-pricing", "Pricing", obj{"version_id": str, "version": integer, "currency": str, "unit_tokens": integer, "input_micros": integer, "output_micros": integer, "cache_micros": integer, "reasoning_micros": integer, "effective_from": obj{"type": "string", "format": "date-time"}}, []string{"version_id", "version", "currency", "unit_tokens", "effective_from"}},
	} {
		s["Create"+r.out] = fields(r.props, r.required...)
		page(r.out+"Page", r.out, true, false)
		add("POST", "/admin/v1/"+r.path, "catalog:write", "Create"+r.out, r.out, 201, false)
		add("GET", "/admin/v1/"+r.path, "catalog:read", "", r.out+"Page", 200, false, "after", "model_id")
		add("PATCH", "/admin/v1/"+r.path+"/{id}/state", "catalog:write", "StateRequest", r.out, 200, false)
	}
	add("PATCH", "/admin/v1/models/{id}/visibility", "catalog:write", "VisibilityRequest", "Model", 200, false)
	add("GET", "/admin/v1/model-pricing/{id}", "catalog:read", "", "Pricing", 200, false)
	add("GET", "/admin/v1/endpoints/{id}/history", "catalog:read", "", "TargetHistory", 200, false)
	add("POST", "/admin/v1/policies", "policy:write", "CreatePolicy", "Policy", 201, true)
	add("GET", "/admin/v1/policies/{id}", "policy:read", "", "Policy", 200, true)
	add("POST", "/admin/v1/policies/{id}/versions", "policy:write", "CreatePolicyVersion", "CreatedPolicyVersion", 201, true)
	add("GET", "/admin/v1/policies/{id}/versions/{version}", "policy:read", "", "PolicyVersion", 200, true)
	add("POST", "/admin/v1/policies/{id}/publish", "policy:write", "PublishRequest", "Policy", 200, true)
	add("POST", "/admin/v1/policies/{id}/revoke", "policy:write", "RevokeRequest", "Policy", 200, true)
	add("GET", "/v1/models", "inference:invoke", "", "AliasPage", 200, true, "after")
	add("GET", "/admin/v1/audit", "audit:read", "", "AuditPage", 200, false, "after")
	doc := obj{"openapi": "3.1.0", "info": obj{"title": "Hybrid AI Gateway M2 administration", "version": "0.2.0", "description": "M2 current wire contract. Admin routes use the management listener only. Bearer scopes are exact; tenant/project binding is derived from the credential. No production inference or M5 usage/budget endpoints. Business validation also applies. Audit rows retain sqlc Go field names. Policy conflict errors retain the existing string shape."}, "security": []any{obj{"bearerAuth": []string{}}}, "paths": paths, "components": obj{"securitySchemes": obj{"bearerAuth": obj{"type": "http", "scheme": "bearer"}}, "schemas": s}}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		panic(err)
	}
	if err = os.WriteFile("api/openapi/admin-m2.yaml", append(b, '\n'), 0644); err != nil {
		panic(err)
	}
}
