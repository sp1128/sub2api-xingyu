CREATE TABLE IF NOT EXISTS conversation_archive_index (
    id BIGSERIAL PRIMARY KEY,

    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,

    model TEXT NOT NULL DEFAULT '',
    endpoint TEXT NOT NULL,

    object_key TEXT NOT NULL,
    line_no INTEGER NOT NULL CHECK (line_no > 0),
    bytes INTEGER NOT NULL CHECK (bytes >= 0),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_conversation_archive_object_line
        UNIQUE (object_key, line_no)
);

CREATE INDEX IF NOT EXISTS idx_conversation_archive_user_created
    ON conversation_archive_index (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_conversation_archive_apikey_created
    ON conversation_archive_index (api_key_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_conversation_archive_created
    ON conversation_archive_index (created_at);

COMMENT ON TABLE conversation_archive_index IS
    'Conversation archive object index. No conversation content stored.';

COMMENT ON COLUMN conversation_archive_index.object_key IS
    'R2 object key or relative local archive path';

COMMENT ON COLUMN conversation_archive_index.line_no IS
    'One-based JSONL line number after gzip decompression';

COMMENT ON COLUMN conversation_archive_index.bytes IS
    'Uncompressed JSONL line bytes including newline';
