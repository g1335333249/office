ALTER TABLE messages ADD COLUMN reaction_version BIGINT NOT NULL DEFAULT 0;

CREATE TABLE message_reactions (
  message_id BIGINT NOT NULL,
  user_id INT NOT NULL,
  emoji VARCHAR(16) COLLATE utf8mb4_bin NOT NULL,
  PRIMARY KEY(message_id,user_id,emoji),
  FOREIGN KEY(message_id) REFERENCES messages(id) ON DELETE CASCADE,
  FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
