-- +goose Up
-- Existing rows get 0, so each level keeps its name order until someone reorders it.
ALTER TABLE categories ADD COLUMN sort_order integer NOT NULL DEFAULT 0
    CONSTRAINT categories_sort_order_check CHECK (sort_order >= 0);

-- +goose Down
-- Dropping the column discards the manual order. Do not run it on a database with data.
ALTER TABLE categories DROP COLUMN sort_order;
