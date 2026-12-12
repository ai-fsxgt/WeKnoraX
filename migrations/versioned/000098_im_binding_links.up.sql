-- The IM conversation now initiates the request. A web user claims it later.
DROP INDEX IF EXISTS idx_im_binding_requests_user_pending;
UPDATE im_binding_requests
SET status = 'cancelled', cancelled_at = NOW(), updated_at = NOW()
WHERE status = 'pending' AND user_id IS NOT NULL;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_attribute
               WHERE attrelid = 'im_binding_requests'::regclass AND attname = 'code_hash') THEN
        ALTER TABLE im_binding_requests RENAME COLUMN code_hash TO token_hash;
        ALTER TABLE im_binding_requests RENAME COLUMN claimed_external_user_id TO external_user_id;
    END IF;
END $$;

ALTER TABLE im_binding_requests
    ALTER COLUMN user_id DROP NOT NULL,
    ALTER COLUMN tenant_id DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS chat_type VARCHAR(20) CHECK (chat_type IN ('direct', 'group')),
    ADD COLUMN IF NOT EXISTS external_user_name VARCHAR(255) NOT NULL DEFAULT '';

UPDATE im_binding_requests r
SET chat_type = b.chat_type, external_user_name = b.external_user_name
FROM im_user_bindings b
WHERE r.binding_id = b.id AND r.chat_type IS NULL;
