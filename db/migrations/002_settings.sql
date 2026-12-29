-- +goose Up
ALTER TABLE users ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN accent_hue INTEGER NOT NULL DEFAULT 325;
ALTER TABLE users ADD COLUMN theme TEXT NOT NULL DEFAULT 'system'; -- 'system', 'light', 'dark'

-- +goose Down
ALTER TABLE users DROP COLUMN theme;
ALTER TABLE users DROP COLUMN accent_hue;
ALTER TABLE users DROP COLUMN display_name;
