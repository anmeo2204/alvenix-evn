-- +goose Up
ALTER TABLE users ADD COLUMN display_name text NOT NULL DEFAULT ''
    CONSTRAINT users_display_name_length CHECK (char_length(display_name) <= 100);

-- +goose Down
ALTER TABLE users DROP COLUMN display_name;
