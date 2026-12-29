CREATE TABLE IF NOT EXISTS users (
  id INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  username VARCHAR(40) UNIQUE NOT NULL,
  display_name VARCHAR(60) NOT NULL,
  password_hash VARBINARY(100) NOT NULL,
  is_admin BOOLEAN NOT NULL DEFAULT FALSE,
  enabled BOOLEAN NOT NULL DEFAULT TRUE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sessions (
  token BINARY(32) PRIMARY KEY,
  user_id INT NOT NULL,
  expires DATETIME NOT NULL,
  FOREIGN KEY(user_id) REFERENCES users(id),
  INDEX(expires)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS conversations (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  kind VARCHAR(16) NOT NULL,
  dm_key VARCHAR(48) UNIQUE,
  title VARCHAR(120)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS members (
  conversation_id BIGINT NOT NULL,
  user_id INT NOT NULL,
  PRIMARY KEY(conversation_id,user_id),
  FOREIGN KEY(conversation_id) REFERENCES conversations(id),
  FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS messages (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  conversation_id BIGINT NOT NULL,
  sender INT NOT NULL,
  kind VARCHAR(16) NOT NULL,
  body TEXT NOT NULL,
  size BIGINT NOT NULL DEFAULT 0,
  created BIGINT NOT NULL,
  INDEX(conversation_id,id),
  FOREIGN KEY(conversation_id) REFERENCES conversations(id),
  FOREIGN KEY(sender) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS receipts (
  message_id BIGINT NOT NULL,
  user_id INT NOT NULL,
  seen BIGINT,
  PRIMARY KEY(message_id,user_id),
  INDEX(user_id,seen,message_id),
  FOREIGN KEY(message_id) REFERENCES messages(id),
  FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB;
