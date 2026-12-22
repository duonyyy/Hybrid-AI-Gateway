// Generated from current M2 contract. Run npm run generate.
export type Alias = {
  "created": number | bigint;
  "id": string;
  "object": string;
  "owned_by": string;
};
export type AliasPage = {
  "data": (Alias)[] | null;
  "next_after"?: string;
  "object": "list";
};
export type AuditEvent = {
  "Action": string;
  "ActorKeyID": string;
  "CorrelationID": string;
  "NewVersion": string;
  "OccurredAt": string;
  "OperationID": string;
  "Outcome": string;
  "PreviousVersion": string;
  "ProjectID": string | null;
  "ResourceID": string;
  "TenantID": string;
};
export type AuditPage = {
  "data": (AuditEvent)[] | null;
  "limit": 100;
};
export type Capabilities = {
  "audio": boolean;
  "chat": boolean;
  "context_tokens": number | bigint;
  "embedding_dimensions": boolean;
  "embeddings": boolean;
  "images": boolean;
  "max_output_tokens": number | bigint;
  "sampling": boolean;
  "stop": boolean;
  "streaming": boolean;
  "structured_output": boolean;
  "tools": boolean;
};
export type CreateCredential = {
  "provider_id": string;
  "reference": string;
};
export type CreateEndpoint = {
  "base_url": string;
  "capabilities": Capabilities;
  "capacity_domain": string;
  "credential_id"?: string;
  "policy_id": string;
  "region": string;
  "usage_reporting": string;
  "version_id": string;
};
export type CreateModel = {
  "capabilities": Capabilities;
  "name": string;
  "project_id"?: string;
  "provider_id": string;
  "visible"?: boolean;
};
export type CreateModelVersion = {
  "capabilities": Capabilities;
  "model_id": string;
  "upstream_model": string;
  "usage_reporting": string;
  "version": string;
};
export type CreatePolicy = {
  "name": string;
  "project_id"?: string;
};
export type CreatePolicyVersion = {
  "expected_revision": number | bigint;
  "spec": PolicySpec;
};
export type CreatePricing = {
  "cache_micros"?: number | bigint;
  "currency": string;
  "effective_from": string;
  "input_micros"?: number | bigint;
  "output_micros"?: number | bigint;
  "reasoning_micros"?: number | bigint;
  "unit_tokens": number | bigint;
  "version": number | bigint;
  "version_id": string;
};
export type CreateProvider = {
  "kind": "openai" | "anthropic" | "gemini" | "vllm" | "sglang" | "ollama" | "openai-compatible";
  "name": string;
};
export type CreatedPolicyVersion = {
  "policy": Policy;
  "version": PolicyVersion;
};
export type Credential = {
  "active": boolean;
  "created_at": string;
  "id": string;
  "provider_id": string;
  "revision": number | bigint;
};
export type CredentialPage = {
  "data": (Credential)[] | null;
  "limit": 100;
  "next_after"?: string;
};
export type Endpoint = {
  "active": boolean;
  "capabilities": {
  "audio": boolean;
  "chat": boolean;
  "context_tokens": number | bigint;
  "embedding_dimensions": boolean;
  "embeddings": boolean;
  "images": boolean;
  "max_output_tokens": number | bigint;
  "sampling": boolean;
  "stop": boolean;
  "streaming": boolean;
  "structured_output": boolean;
  "tools": boolean;
};
  "created_at": string;
  "id": string;
  "model_id": string;
  "provider_id": string;
  "region": string;
  "revision": number | bigint;
  "usage_reporting": string;
  "version_id": string;
};
export type EndpointPage = {
  "data": (Endpoint)[] | null;
  "limit": 100;
  "next_after"?: string;
};
export type Error = {
  "error": {
  "code": string;
  "message": string;
  "operation_id"?: string;
  "resource_id"?: string;
};
};
export type IssueRequest = {
  "expires_at"?: string | null;
  "project_id"?: string;
  "scopes": (string)[] | null;
};
export type IssuedKey = {
  "key": Key;
  "secret": string;
};
export type Key = {
  "created_at": string;
  "expires_at"?: string | null;
  "id": string;
  "project_id"?: string;
  "revoked_at"?: string | null;
  "scopes": (string)[] | null;
  "tenant_id": string;
};
export type KeyPage = {
  "data": (Key)[] | null;
  "limit": 100;
};
export type Model = {
  "active": boolean;
  "capabilities": {
  "audio": boolean;
  "chat": boolean;
  "context_tokens": number | bigint;
  "embedding_dimensions": boolean;
  "embeddings": boolean;
  "images": boolean;
  "max_output_tokens": number | bigint;
  "sampling": boolean;
  "stop": boolean;
  "streaming": boolean;
  "structured_output": boolean;
  "tools": boolean;
};
  "created_at": string;
  "id": string;
  "name": string;
  "project_id"?: string;
  "provider_id": string;
  "revision": number | bigint;
  "visible": boolean;
};
export type ModelPage = {
  "data": (Model)[] | null;
  "limit": 100;
  "next_after"?: string;
};
export type ModelVersion = {
  "active": boolean;
  "capabilities": {
  "audio": boolean;
  "chat": boolean;
  "context_tokens": number | bigint;
  "embedding_dimensions": boolean;
  "embeddings": boolean;
  "images": boolean;
  "max_output_tokens": number | bigint;
  "sampling": boolean;
  "stop": boolean;
  "streaming": boolean;
  "structured_output": boolean;
  "tools": boolean;
};
  "created_at": string;
  "id": string;
  "model_id": string;
  "provider_id": string;
  "revision": number | bigint;
  "supported_parameters": (string)[];
  "usage_reporting": string;
  "version": string;
};
export type ModelVersionPage = {
  "data": (ModelVersion)[] | null;
  "limit": 100;
  "next_after"?: string;
};
export type NameRequest = {
  "name": string;
};
export type Policy = {
  "active_version_id"?: string;
  "created_at": string;
  "id": string;
  "name": string;
  "project_id"?: string;
  "published_at"?: string | null;
  "revision": number | bigint;
  "revocation_epoch": number | bigint;
};
export type PolicyError = Error | {
  "error": "policy_conflict" | "policy_snapshot_unavailable";
};
export type PolicySpec = {
  "aliases": (string)[] | null;
  "allow_cloud": boolean;
  "allowed_endpoints": (string)[] | null;
  "allowed_models": (string)[] | null;
  "allowed_providers": (string)[] | null;
  "candidates": ({
  "endpoint_id": string;
  "model_id": string;
  "model_version_id": string;
  "pricing_id": string;
  "provider_id": string;
})[] | null;
  "fallback_endpoints": (string)[] | null;
  "local_only": boolean;
  "regions": (string)[] | null;
  "required_capabilities": {
  "audio": boolean;
  "chat": boolean;
  "context_tokens": number | bigint;
  "embedding_dimensions": boolean;
  "embeddings": boolean;
  "images": boolean;
  "max_output_tokens": number | bigint;
  "sampling": boolean;
  "stop": boolean;
  "streaming": boolean;
  "structured_output": boolean;
  "tools": boolean;
};
  "spending"?: {
  "currency": string;
  "max_period_micros": number | bigint;
  "max_request_micros": number | bigint;
  "period_seconds": number | bigint;
} | null;
  "strategies": (string)[] | null;
};
export type PolicyVersion = {
  "created_at": string;
  "id": string;
  "ordinal": number | bigint;
  "policy_id": string;
  "spec": {
  "aliases": (string)[] | null;
  "allow_cloud": boolean;
  "allowed_endpoints": (string)[] | null;
  "allowed_models": (string)[] | null;
  "allowed_providers": (string)[] | null;
  "candidates": ({
  "endpoint_id": string;
  "model_id": string;
  "model_version_id": string;
  "pricing_id": string;
  "provider_id": string;
})[] | null;
  "fallback_endpoints": (string)[] | null;
  "local_only": boolean;
  "regions": (string)[] | null;
  "required_capabilities": {
  "audio": boolean;
  "chat": boolean;
  "context_tokens": number | bigint;
  "embedding_dimensions": boolean;
  "embeddings": boolean;
  "images": boolean;
  "max_output_tokens": number | bigint;
  "sampling": boolean;
  "stop": boolean;
  "streaming": boolean;
  "structured_output": boolean;
  "tools": boolean;
};
  "spending"?: {
  "currency": string;
  "max_period_micros": number | bigint;
  "max_request_micros": number | bigint;
  "period_seconds": number | bigint;
} | null;
  "strategies": (string)[] | null;
};
};
export type Pricing = {
  "active": boolean;
  "cache_micros": number | bigint;
  "created_at": string;
  "currency": string;
  "effective_from": string;
  "id": string;
  "input_micros": number | bigint;
  "model_id": string;
  "output_micros": number | bigint;
  "reasoning_micros": number | bigint;
  "revision": number | bigint;
  "unit_tokens": number | bigint;
  "version": number | bigint;
  "version_id": string;
};
export type PricingPage = {
  "data": (Pricing)[] | null;
  "limit": 100;
  "next_after"?: string;
};
export type Project = {
  "active": boolean;
  "created_at": string;
  "id": string;
  "name": string;
  "tenant_id": string;
};
export type ProjectPage = {
  "data": (Project)[] | null;
  "limit": 100;
};
export type Provider = {
  "active": boolean;
  "created_at": string;
  "id": string;
  "kind": string;
  "name": string;
  "revision": number | bigint;
};
export type ProviderPage = {
  "data": (Provider)[] | null;
  "limit": 100;
  "next_after"?: string;
};
export type PublishRequest = {
  "expected_revision": number | bigint;
  "version_id": string;
};
export type RevokeRequest = {
  "expected_revision": number | bigint;
};
export type StateRequest = {
  "active": boolean;
  "revision": number | bigint;
};
export type TargetHistory = {
  "endpoint": Endpoint;
  "model": Model;
  "provider": Provider;
  "version": ModelVersion;
};
export type Tenant = {
  "active": boolean;
  "created_at": string;
  "id": string;
  "name": string;
  "revocation_epoch": number | bigint;
};
export type UpdateRequest = {
  "active": boolean;
  "name": string;
};
export type VisibilityRequest = {
  "revision": number | bigint;
  "visible": boolean;
};