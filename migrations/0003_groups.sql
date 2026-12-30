ALTER TABLE conversations
  ADD COLUMN owner_id INT NULL,
  ADD CONSTRAINT fk_conversation_owner FOREIGN KEY (owner_id) REFERENCES users(id);

ALTER TABLE members
  ADD COLUMN is_manager BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN joined_after BIGINT NOT NULL DEFAULT 0;
