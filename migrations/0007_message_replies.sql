ALTER TABLE messages
  ADD COLUMN reply_to BIGINT NULL,
  ADD CONSTRAINT fk_message_reply FOREIGN KEY (reply_to) REFERENCES messages(id);
