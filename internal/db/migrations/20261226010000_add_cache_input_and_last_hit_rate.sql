-- +goose Up
-- +goose StatementBegin
ALTER TABLE sessions ADD COLUMN cache_input_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN last_cache_hit_rate REAL NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE sessions DROP COLUMN cache_input_tokens;
ALTER TABLE sessions DROP COLUMN last_cache_hit_rate;
-- +goose StatementEnd
