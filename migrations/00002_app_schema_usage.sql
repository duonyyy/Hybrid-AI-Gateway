-- +goose Up
GRANT USAGE ON SCHEMA gateway_meta TO hgw_app;
REVOKE CREATE ON SCHEMA gateway_meta FROM PUBLIC, hgw_app;
GRANT SELECT ON TABLE gateway_meta.foundation_info TO hgw_app;

-- +goose Down
REVOKE SELECT ON TABLE gateway_meta.foundation_info FROM hgw_app;
REVOKE USAGE ON SCHEMA gateway_meta FROM hgw_app;
