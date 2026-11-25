-- +goose Up
ALTER TABLE users ADD COLUMN auth_generation bigint NOT NULL DEFAULT 0
    CONSTRAINT users_auth_generation_nonnegative CHECK (auth_generation >= 0);

-- +goose Down
ALTER TABLE users DROP COLUMN auth_generation;
