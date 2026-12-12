CREATE TABLE im_binding_codes_new (
    id TEXT PRIMARY KEY,
    code_hash TEXT NOT NULL UNIQUE,
    im_channel_id TEXT NOT NULL REFERENCES im_channels(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'consumed', 'cancelled')),
    claimed_external_user_id TEXT NOT NULL DEFAULT '',
    binding_id TEXT REFERENCES im_user_bindings(id) ON DELETE SET NULL,
    expires_at DATETIME NOT NULL,
    consumed_at DATETIME,
    cancelled_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO im_binding_codes_new (
    id, code_hash, im_channel_id, user_id, tenant_id, status, claimed_external_user_id, binding_id,
    expires_at, consumed_at, cancelled_at, created_at, updated_at
)
SELECT id, token_hash, im_channel_id, user_id, tenant_id, status, external_user_id, binding_id,
       expires_at, consumed_at, cancelled_at, created_at, updated_at
FROM im_binding_requests WHERE user_id IS NOT NULL;

DROP TABLE im_binding_requests;
ALTER TABLE im_binding_codes_new RENAME TO im_binding_requests;
CREATE INDEX idx_im_binding_requests_owner ON im_binding_requests(user_id, created_at DESC);
CREATE INDEX idx_im_binding_requests_channel_status ON im_binding_requests(im_channel_id, status, expires_at);
CREATE UNIQUE INDEX idx_im_binding_requests_user_pending
    ON im_binding_requests(im_channel_id, user_id) WHERE status = 'pending';
