-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- Where a draft goes and whom it is from. Without sender_address it is the user name, when that is
-- an address.
ALTER TABLE mailboxes
    ADD COLUMN drafts_folder  text CHECK (char_length(drafts_folder) BETWEEN 1 AND 500),
    ADD COLUMN sender_address text CHECK (char_length(sender_address) BETWEEN 1 AND 320);

-- +goose Down
ALTER TABLE mailboxes DROP COLUMN sender_address, DROP COLUMN drafts_folder;
