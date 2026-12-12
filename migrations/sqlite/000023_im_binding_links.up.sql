-- SQLite requires rebuilding the table to make user_id and tenant_id nullable.
CREATE TABLE im_binding_links_new (
    id TEXT PRIMARY KEY,
    token_hash TEXT NOT NULL UNIQUE,
    im_channel_id TEXT NOT NULL REFERENCES im_channels(id) ON DELETE CASCADE,
    user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
    tenant_id INTEGER REFERENCES tenants(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'consumed', 'cancelled')),
    external_user_id TEXT NOT NULL,
    binding_id TEXT REFERENCES im_user_bindings(id) ON DELETE SET NULL,
    expires_at DATETIME NOT NULL,
    consumed_at DATETIME,
    cancelled_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    chat_type TEXT CHECK (chat_type IN ('direct', 'group')),
    external_user_name TEXT NOT NULL DEFAULT ''
);

UPDATE im_binding_requests
SET status = 'cancelled', cancelled_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE status = 'pending' AND user_id IS NOT NULL;

-- Dirty recovery may replay this migration after the table swap committed.
-- The empty NATURAL LEFT JOIN supplies NULL only for columns missing from
-- the source schema. Shared columns keep their original values.
WITH requests AS (
    SELECT * FROM im_binding_requests
    NATURAL LEFT JOIN (
        SELECT NULL AS code_hash, NULL AS claimed_external_user_id,
               NULL AS token_hash, NULL AS external_user_id,
               NULL AS chat_type, NULL AS external_user_name
        WHERE 0
    )
)
INSERT INTO im_binding_links_new (
    id, token_hash, im_channel_id, user_id, tenant_id, status, external_user_id, binding_id,
    expires_at, consumed_at, cancelled_at, created_at, updated_at, chat_type, external_user_name
)
SELECT r.id, COALESCE(r.token_hash, r.code_hash), r.im_channel_id, r.user_id, r.tenant_id, r.status,
       COALESCE(r.external_user_id, r.claimed_external_user_id), r.binding_id,
       r.expires_at, r.consumed_at, r.cancelled_at, r.created_at, r.updated_at,
       COALESCE(r.chat_type, b.chat_type), COALESCE(r.external_user_name, b.external_user_name, '')
FROM requests r
LEFT JOIN im_user_bindings b ON r.code_hash IS NOT NULL AND b.id = r.binding_id;

DROP TABLE im_binding_requests;
ALTER TABLE im_binding_links_new RENAME TO im_binding_requests;
CREATE INDEX idx_im_binding_requests_owner ON im_binding_requests(user_id, created_at DESC);
CREATE INDEX idx_im_binding_requests_channel_status ON im_binding_requests(im_channel_id, status, expires_at);
