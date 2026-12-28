-- +goose Up
CREATE UNIQUE INDEX roster_swaps_one_pending_assignment_key ON roster_swaps(assignment_id) WHERE status='pending';
-- +goose Down
DROP INDEX roster_swaps_one_pending_assignment_key;
