-- Unclaimed links have no web user or workspace and cannot be used as codes.
DELETE FROM im_binding_requests WHERE user_id IS NULL;
ALTER TABLE im_binding_requests
    ALTER COLUMN user_id SET NOT NULL,
    ALTER COLUMN tenant_id SET NOT NULL,
    DROP COLUMN IF EXISTS chat_type,
    DROP COLUMN IF EXISTS external_user_name;
ALTER TABLE im_binding_requests RENAME COLUMN token_hash TO code_hash;
ALTER TABLE im_binding_requests RENAME COLUMN external_user_id TO claimed_external_user_id;
CREATE UNIQUE INDEX IF NOT EXISTS idx_im_binding_requests_user_pending
    ON im_binding_requests(im_channel_id, user_id) WHERE status = 'pending';
